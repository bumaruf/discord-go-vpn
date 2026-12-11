package io.github.bumaruf.discordgovpn

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import io.github.bumaruf.discordgovpn.ui.AppTheme
import io.github.bumaruf.discordgovpn.ui.MainScreen
import io.github.bumaruf.discordgovpn.ui.ScreenActions
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity(), ScreenActions {
    /** What to start once Android grants the VPN, and what to say if it doesn't. */
    private var pendingStart: (() -> Unit)? = null
    private var pendingDenied: (() -> Unit)? = null

    private val vpnConsent = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        if (result.resultCode == RESULT_OK) pendingStart?.invoke() else pendingDenied?.invoke()
        pendingStart = null
        pendingDenied = null
    }

    // Without it the notification is hidden, but the tunnel works the same.
    private val notificationPermission = registerForActivityResult(ActivityResultContracts.RequestPermission()) {}

    private val confPicker = registerForActivityResult(ActivityResultContracts.OpenDocument()) { uri: Uri? ->
        if (uri == null) return@registerForActivityResult
        if (Profiles.importConf(this, uri)) {
            connect(null)
        } else {
            Tunnel.reportConnectError(getString(R.string.conf_unreadable))
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(android.graphics.Color.BLACK),
            navigationBarStyle = SystemBarStyle.dark(android.graphics.Color.BLACK),
        )
        super.onCreate(savedInstanceState)
        setContent { AppTheme { MainScreen(this) } }

        // Like the desktop reopening Discord in each new connection, but only while
        // this screen shows: Android doesn't let an app in the background open another.
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.RESUMED) {
                Tunnel.discordRequests.collect { openDiscord() }
            }
        }

        if (savedInstanceState == null) handleIntent(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIntent(intent)
    }

    private fun handleIntent(intent: Intent?) {
        if (intent?.getBooleanExtra(EXTRA_CONNECT, false) == true && Tunnel.status.value == null) {
            connect(null)
        }
        intent?.data?.let { Account.openLink(it.toString()) }
    }

    /** Asks for the VPN permission when Android hasn't given it yet, then runs start. */
    private fun withVpn(start: () -> Unit, denied: () -> Unit) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        val consent = VpnService.prepare(this)
        if (consent != null) {
            pendingStart = start
            pendingDenied = denied
            vpnConsent.launch(consent)
        } else {
            start()
        }
    }

    override fun connect(token: String?) = withVpn(
        start = { ContextCompat.startForegroundService(this, TunnelService.connectIntent(this, token)) },
        denied = { Tunnel.reportConnectError(getString(R.string.vpn_denied)) },
    )

    override fun startRooms() = withVpn(
        start = { ContextCompat.startForegroundService(this, TunnelService.intent(this, TunnelService.ACTION_ROOMS_UP)) },
        denied = { RoomsNet.reportError(getString(R.string.rooms_vpn_denied)) },
    )

    override fun stopRooms() {
        startService(TunnelService.intent(this, TunnelService.ACTION_ROOMS_DOWN))
    }

    override fun copy(text: String) {
        getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText(text, text))
    }

    override fun share(text: String) {
        val send = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text)
        startActivity(Intent.createChooser(send, null))
    }

    override fun disconnect() {
        startService(TunnelService.intent(this, TunnelService.ACTION_STOP))
    }

    override fun reconnect() {
        startService(TunnelService.intent(this, TunnelService.ACTION_RECONNECT))
    }

    override fun useToken(typed: String): String? = Tunnel.useToken(typed)

    override fun openDiscord() {
        packageManager.getLaunchIntentForPackage(TunnelService.DISCORD_PACKAGE)?.let { startActivity(it) }
    }

    override fun pickConf() {
        // A .conf has no registered MIME type.
        confPicker.launch(arrayOf("*/*"))
    }

    override fun changeToken() {
        Profiles.forgetAll(this)
        Tunnel.reportConnectError(null)
    }

    override fun hasProfile(): Boolean = Profiles.hasAny(this) || Account.info.value != null

    override fun deviceLabel(): String = Profiles.deviceLabel(this)

    companion object {
        const val EXTRA_CONNECT = "connect"
    }
}
