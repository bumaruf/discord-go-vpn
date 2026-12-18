package io.github.bumaruf.discordgovpn

import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.getAndUpdate
import org.json.JSONObject

data class AccountInfo(val email: String, val nickname: String)

/**
 * The signed-in account, which leases Discord's tunnel in place of a connection token.
 * The Go side keeps the session in the app's files.
 */
object Account {
    private val _info = MutableStateFlow(load())

    /** null while no one is signed in. */
    val info: StateFlow<AccountInfo?> = _info

    /** Reads the session again, after a login or once the server refused it. */
    fun reload() {
        _info.value = load()
    }

    private fun load(): AccountInfo? {
        val raw = Mobile.accountJSON()
        if (raw.isEmpty()) return null
        val o = JSONObject(raw)
        return AccountInfo(o.optString("email"), o.optString("nickname"))
    }

    private val _loginLink = MutableStateFlow<String?>(null)

    /** A shade://login link the app was opened with, until the sign-in screen takes it. */
    val loginLink: StateFlow<String?> = _loginLink

    fun openLoginLink(raw: String) {
        _loginLink.value = raw
    }

    fun takeLoginLink(): String? = _loginLink.getAndUpdate { null }

    /**
     * Signs in with a login QR the PC shows, read by the app or opened as a link; the session
     * is this phone's own. Blocks on the network and throws with the translated reason.
     */
    fun redeemLoginQR(raw: String, device: String) {
        val link = Mobile.parseLoginLink(raw)
        Mobile.redeemLoginQR(link.server, link.code, device)
        reload()
    }

    /** Blocks on the network. */
    fun logout() {
        Mobile.logout()
        reload()
    }
}
