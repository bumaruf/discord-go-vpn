package io.github.bumaruf.discordgovpn

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.os.SystemClock

/** Opens the screen and has it connect. */
class ConnectActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        requestedAt = SystemClock.elapsedRealtime()
        startActivity(Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        // Theme.NoDisplay requires finishing before the activity resumes.
        finish()
    }

    companion object {
        private const val REQUEST_TTL_MS = 5_000L

        private var requestedAt: Long? = null

        /**
         * True once per request. It expires because Android may bring the screen's task
         * forward without telling the screen, with the VPN consent open for one.
         */
        fun takeRequest(): Boolean {
            val at = requestedAt ?: return false
            requestedAt = null
            return SystemClock.elapsedRealtime() - at < REQUEST_TTL_MS
        }
    }
}
