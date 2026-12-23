package errorreport

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	maxFrames    = 50 // Sentry's own limit
	maxCrashSize = 1 << 20
	appModule    = "github.com/bumaruf/discord-go-vpn/"
)

// CatchCrashes has the runtime write this process's crash to a file, and queues the one the
// process before it left there. Call it once, as early as possible.
func (r *Reporter) CatchCrashes() {
	if r == nil {
		return
	}
	// Named by its release: an update may come between the crash and the start that reports it.
	prefix := r.path("crash-" + r.opts.Process + "@")
	file := prefix + r.opts.Release
	left, _ := filepath.Glob(prefix + "*")
	for _, old := range left {
		data, _ := os.ReadFile(old)
		if len(data) > maxCrashSize {
			data = data[:maxCrashSize]
		}
		if f, ok := parseCrash(string(data)); ok {
			f.release = strings.TrimPrefix(old, prefix)
			r.queue(f)
		}
		_ = os.Remove(old)
	}
	if os.MkdirAll(r.opts.Dir, 0o700) != nil {
		return
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return
	}
	// The runtime keeps a copy of the descriptor.
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	_ = f.Close()
}

// runtimeCauses are the runtime's own words for what went wrong. A panic with any other message
// is only a "panic", since the message may be about the person.
var runtimeCauses = []string{
	"nil pointer dereference", "index out of range", "slice bounds out of range", "integer divide by zero",
	"nil map", "invalid memory address", "interface conversion", "concurrent map writes",
	"concurrent map read and map write", "concurrent map iteration and map write", "close of closed channel",
	"close of nil channel", "send on closed channel", "stack overflow", "out of memory", "all goroutines are asleep",
	"unlock of unlocked mutex", "negative WaitGroup counter",
}

func runtimeCause(message string) string {
	for _, cause := range runtimeCauses {
		if strings.Contains(message, cause) {
			return cause
		}
	}
	return ""
}

func panicCause(value any) string {
	if err, ok := value.(runtime.Error); ok {
		if cause := runtimeCause(err.Error()); cause != "" {
			return cause
		}
	}
	return "panic"
}

// parseCrash reads what the runtime prints as it dies. It indents a message's own lines, so none
// passes for a stack.
func parseCrash(text string) (failure, bool) {
	lines := strings.Split(text, "\n")
	f := failure{code: Crash, fatal: true}
	for _, line := range lines {
		if message, ok := strings.CutPrefix(line, "fatal error: "); ok {
			if f.cause = runtimeCause(message); f.cause == "" {
				f.cause = "fatal error"
			}
			break
		}
		if message, ok := strings.CutPrefix(line, "panic: "); ok {
			f.cause = "panic"
			if own, ok := strings.CutPrefix(message, "runtime error: "); ok {
				if cause := runtimeCause(own); cause != "" {
					f.cause = cause
				}
			}
			break
		}
		if strings.HasPrefix(line, "SIG") {
			f.cause = "signal"
			break
		}
	}
	f.frames = parseStack(lines)
	if f.cause == "" && len(f.frames) > 0 {
		// The runtime prints a fatal error's own line only to stderr.
		f.cause = "fatal error"
	}
	return f, f.cause != ""
}

func currentStack() []frame { return parseStack(strings.Split(string(debug.Stack()), "\n")) }

var (
	goroutineLine = regexp.MustCompile(`^goroutine \d+.*\[.*\]:$`)
	fileLine      = regexp.MustCompile(`^\t(.+?):(\d+)( \+0x[0-9a-f]+.*)?$`)
	functionName  = regexp.MustCompile(`^[\w./*()\[\]·~%,-]+$`)
)

// parseStack reads the first goroutine, the one that failed, newest frame first and starting at
// the code that panicked. Arguments are dropped: they are values of this computer's memory.
func parseStack(lines []string) []frame {
	start := 0
	for start < len(lines) && !goroutineLine.MatchString(lines[start]) {
		start++
	}
	var frames []frame
	for i := start + 1; i+1 < len(lines) && lines[i] != ""; i++ {
		name, created := strings.CutPrefix(lines[i], "created by ")
		if created {
			name, _, _ = strings.Cut(name, " in goroutine ")
		} else {
			name, _, _ = cutLast(name, "(")
		}
		at := fileLine.FindStringSubmatch(lines[i+1])
		if at == nil || !functionName.MatchString(name) {
			continue
		}
		i++
		line, _ := strconv.Atoi(at[2])
		frames = append(frames, frame{
			Function: name, Filename: sourceFile(at[1]), Line: line,
			InApp: strings.HasPrefix(name, "main.") || strings.HasPrefix(name, appModule),
		})
	}
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].Function == "panic" {
			frames = frames[i+1:]
			for len(frames) > 0 && strings.HasPrefix(frames[0].Function, "runtime.") {
				frames = frames[1:]
			}
			break
		}
	}
	return frames[:min(len(frames), maxFrames)]
}

// sourceFile keeps the path of a release, which -trimpath starts at the module. Any other build
// has the folders of whoever built it, so only the name stays.
func sourceFile(file string) string {
	file = strings.ReplaceAll(file, `\`, "/")
	if path.IsAbs(file) || strings.Contains(file, ":") {
		return path.Base(file)
	}
	return file
}

var javaFrame = regexp.MustCompile(`^([\w.$<>-]+)\|([\w.$-]*)\|(-?\d+)$`)
var javaClass = regexp.MustCompile(`^[\w.$]+$`)

// JavaCrash queues a crash of the Android app outside Go. Each line of stack is a call, newest
// first, as "class.method|file|line".
func (r *Reporter) JavaCrash(exception, stack string) {
	f := failure{code: Crash, cause: "exception", fatal: true}
	if javaClass.MatchString(exception) {
		f.cause = exception
	}
	for line := range strings.SplitSeq(stack, "\n") {
		at := javaFrame.FindStringSubmatch(line)
		if at == nil || len(f.frames) == maxFrames {
			continue
		}
		number, _ := strconv.Atoi(at[3])
		f.frames = append(f.frames, frame{
			Function: at[1], Filename: at[2], Line: max(number, 0), InApp: strings.HasPrefix(at[1], "io.github.bumaruf."),
		})
	}
	r.queue(f)
}
