package io.github.bumaruf.discordgovpn

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import io.github.bumaruf.discordgovpn.mobile.Mobile

class App : Application() {
    override fun onCreate() {
        super.onCreate()
        Mobile.init(filesDir.path)
        reportCrashes()

        val channel = NotificationChannel(
            TunnelService.CHANNEL_ID,
            getString(R.string.notification_channel),
            NotificationManager.IMPORTANCE_LOW,
        )
        getSystemService(NotificationManager::class.java).createNotificationChannel(channel)
    }

    /** The Go side catches only its own. The message stays here: it may be about the person. */
    private fun reportCrashes() {
        val system = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, error ->
            runCatching {
                val root = generateSequence(error) { it.cause }.take(20).last()
                Mobile.reportCrash(
                    root.javaClass.name,
                    root.stackTrace.take(50).joinToString("\n") { "${it.className}.${it.methodName}|${it.fileName.orEmpty()}|${it.lineNumber}" },
                )
            }
            system?.uncaughtException(thread, error)
        }
    }
}
