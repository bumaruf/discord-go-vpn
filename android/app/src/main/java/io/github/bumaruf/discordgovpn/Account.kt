package io.github.bumaruf.discordgovpn

import io.github.bumaruf.discordgovpn.mobile.CodeRefusal
import io.github.bumaruf.discordgovpn.mobile.Login
import io.github.bumaruf.discordgovpn.mobile.LoginLink
import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.getAndUpdate
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** nickname is empty until the person chooses one. */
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

    /** Takes a nickname changed on the PC. */
    suspend fun refresh() {
        if (_info.value == null) return
        withContext(Dispatchers.IO) { Mobile.refreshAccount() }
        reload()
    }

    private fun signedIn() {
        reload()
        Tunnel.reportConnectError(null)
    }

    private fun load(): AccountInfo? {
        val raw = Mobile.accountJSON()
        if (raw.isEmpty()) return null
        val o = JSONObject(raw)
        return AccountInfo(o.optString("email"), o.optString("nickname"))
    }

    /** The email login whose code the person is typing; it outlives a rotated screen. */
    val login = MutableStateFlow<Login?>(null)

    /** Signs in with the emailed code; null when it was right. */
    suspend fun enterCode(login: Login, code: String): CodeRefusal? = withContext(Dispatchers.IO) {
        val refusal = login.enterCode(code)
        if (refusal == null) {
            Account.login.value = null
            signedIn()
        }
        refusal
    }

    private val _loginLink = MutableStateFlow<String?>(null)

    /** A shade://login link the app was opened with, until a screen takes it. */
    val loginLink: StateFlow<String?> = _loginLink

    fun openLoginLink(raw: String) {
        _loginLink.value = raw
    }

    fun takeLoginLink(): String? = _loginLink.getAndUpdate { null }

    private val _redeeming = MutableStateFlow(false)

    /** A login QR is being redeemed. */
    val redeeming: StateFlow<Boolean> = _redeeming

    /**
     * Signs in with a login QR the PC shows; the session is this phone's own. Fails with
     * the translated reason.
     */
    suspend fun redeemLoginQR(link: LoginLink, device: String): Result<Unit> {
        _redeeming.value = true
        return try {
            withContext(Dispatchers.IO) {
                runCatching {
                    Mobile.redeemLoginQR(link.server, link.code, device)
                    signedIn()
                }
            }
        } finally {
            _redeeming.value = false
        }
    }

    /** Blocks on the network. */
    fun logout() {
        Mobile.logout()
        reload()
    }
}
