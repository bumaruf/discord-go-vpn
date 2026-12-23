package io.github.bumaruf.discordgovpn

import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** What the person chose about the error reports; the Go side keeps it and sends them. */
object ErrorReports {
    const val NOT_TOLD = "not_told"
    const val ON = "on"

    private val _choice = MutableStateFlow(Mobile.errorReports())

    /** NOT_TOLD, ON or "off"; empty in a build that sends none. */
    val choice: StateFlow<String> = _choice

    fun set(on: Boolean) {
        // Not saved, the choice stays as it was, which the screen shows.
        runCatching { Mobile.setErrorReports(on) }
        _choice.value = Mobile.errorReports()
    }
}
