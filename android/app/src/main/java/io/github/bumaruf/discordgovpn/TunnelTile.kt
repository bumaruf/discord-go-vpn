package io.github.bumaruf.discordgovpn

import android.app.PendingIntent
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.SystemClock
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import androidx.core.content.ContextCompat
import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.Job
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.launch

/** The Quick Settings toggle: the Android counterpart of the desktop tray icon. */
class TunnelTile : TileService() {
    private val scope = MainScope()
    private var following: Job? = null

    override fun onStartListening() {
        draw()
        // Android 15 keeps a tapped tile listening until the panel closes, and refresh()
        // does nothing meanwhile.
        following?.cancel()
        following = scope.launch { merge(Tunnel.status, Tunnel.connectError).collect { draw() } }
    }

    override fun onStopListening() {
        following?.cancel()
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    private fun draw() {
        val tile = qsTile ?: return
        val status = Tunnel.status.value
        tile.state = if (status != null) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.label = getString(R.string.tile_label)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = status?.label ?: Mobile.stateLabel(Mobile.StateStopped)
        }
        tile.updateTile()
        openAppIfConnectFailed()
    }

    private fun openAppIfConnectFailed() {
        val at = tappedAt ?: return
        val status = Tunnel.status.value
        if (status == null && Tunnel.connectError.value != null) {
            tappedAt = null
            // Later than this the person moved on, and the app would cover what they opened.
            if (SystemClock.elapsedRealtime() - at < OPEN_APP_WITHIN_MS) openApp(connect = false)
        } else if (status != null && status.state != Mobile.StateStarting) {
            tappedAt = null
        }
    }

    override fun onClick() {
        tappedAt = null
        if (Tunnel.status.value != null) {
            startService(TunnelService.intent(this, TunnelService.ACTION_STOP))
            return
        }
        // The VPN consent, a missing access and a refusal not acted on yet all need the screen.
        // After a refused account, a token saved before it would connect without a word.
        val canConnect = Profiles.hasAny(this) && Mobile.lastRefusal().isEmpty()
        if (VpnService.prepare(this) != null || !canConnect) {
            openApp(connect = canConnect)
            return
        }
        // An older error would read as this tap's.
        Tunnel.reportConnectError(null)
        tappedAt = SystemClock.elapsedRealtime()
        try {
            ContextCompat.startForegroundService(this, TunnelService.connectIntent(this, null))
        } catch (e: IllegalStateException) {
            tappedAt = null
            // Android 12+ may refuse a foreground service started from here.
            openApp(connect = true)
        }
    }

    private fun openApp(connect: Boolean) {
        val screen = if (connect) ConnectActivity::class.java else MainActivity::class.java
        val intent = Intent(this, screen).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(
                PendingIntent.getActivity(this, 0, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(intent)
        }
    }

    companion object {
        private const val OPEN_APP_WITHIN_MS = 5_000L

        /** Set while a tap's connection has no outcome. Static, since the system recreates the service. */
        private var tappedAt: Long? = null

        fun refresh(context: Context) {
            TileService.requestListeningState(context, ComponentName(context, TunnelTile::class.java))
        }
    }
}
