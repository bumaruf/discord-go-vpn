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

    private val _refusal = MutableStateFlow<String?>(null)

    /** Why the last choice couldn't be kept, until read. */
    val refusal: StateFlow<String?> = _refusal

    fun set(on: Boolean) {
        runCatching { Mobile.setErrorReports(on) }.onFailure { _refusal.value = it.message }
        _choice.value = Mobile.errorReports()
    }

    fun refusalRead() {
        _refusal.value = null
    }
}
