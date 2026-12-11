package io.github.bumaruf.discordgovpn

import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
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

    /** Blocks on the network. */
    fun logout() {
        Mobile.logout()
        reload()
    }
}
