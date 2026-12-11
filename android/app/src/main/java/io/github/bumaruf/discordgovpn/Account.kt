package io.github.bumaruf.discordgovpn

import io.github.bumaruf.discordgovpn.mobile.Mobile
import io.github.bumaruf.discordgovpn.mobile.RoomsSession
import io.github.bumaruf.discordgovpn.mobile.RoomsStatus
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import org.json.JSONArray
import org.json.JSONObject

data class AccountInfo(val id: String, val email: String, val nickname: String)

data class Member(
    val accountId: String,
    val nickname: String,
    val address: String,
    val owner: Boolean,
    val online: Boolean,
)

data class Room(
    val id: String,
    val name: String,
    val code: String,
    val ownerId: String,
    val maxMembers: Int,
    val subnet: String,
    val members: List<Member>,
)

data class RoomPreview(val name: String, val ownerNickname: String, val members: Int, val maxMembers: Int)

/** An invite or room link that opened the app. */
data class AppLink(val kind: String, val code: String, val server: String)

/**
 * The account and its rooms, read from the Go side, which keeps the session in the
 * app's files and speaks the same /v2 routes as the desktop. Calls block on the
 * network, so the screen runs them off the main thread.
 */
object Account {
    private val _info = MutableStateFlow(load())

    /** null while no one is signed in. */
    val info: StateFlow<AccountInfo?> = _info

    private val _rooms = MutableStateFlow<List<Room>?>(null)

    /** null until loaded. */
    val rooms: StateFlow<List<Room>?> = _rooms

    private val _link = MutableStateFlow<AppLink?>(null)

    /** A link waiting to be shown on the rooms tab. */
    val link: StateFlow<AppLink?> = _link

    /** Reads the session again, after a login or once the server dropped it. */
    fun reload() {
        _info.value = load()
        if (_info.value == null) _rooms.value = null
    }

    private fun load(): AccountInfo? {
        val raw = Mobile.accountJSON()
        if (raw.isEmpty()) return null
        val o = JSONObject(raw)
        return AccountInfo(o.optString("id"), o.optString("email"), o.optString("nickname"))
    }

    fun logout() {
        Mobile.logout()
        reload()
    }

    /** Loads the rooms; throws with the text to show. */
    fun refreshRooms() {
        try {
            _rooms.value = parseRooms(Mobile.roomsJSON())
        } finally {
            reload()
        }
    }

    fun createRoom(name: String, maxMembers: Int): Room = parseRoom(JSONObject(Mobile.createRoom(name, maxMembers.toLong())))

    fun joinRoom(code: String): Room = parseRoom(JSONObject(Mobile.joinRoom(code)))

    fun previewRoom(code: String): RoomPreview {
        val o = JSONObject(Mobile.previewRoom(code))
        return RoomPreview(o.optString("name"), o.optString("owner_nickname"), o.optInt("members"), o.optInt("max_members"))
    }

    fun leaveRoom(id: String) = Mobile.leaveRoom(id)

    fun deleteRoom(id: String) = Mobile.deleteRoom(id)

    fun openLink(raw: String): Boolean {
        val parsed = Mobile.parseLink(raw)
        if (parsed.isEmpty()) return false
        val o = JSONObject(parsed)
        _link.value = AppLink(o.optString("kind"), o.optString("code"), o.optString("server"))
        return true
    }

    fun linkShown() {
        _link.value = null
    }

    private fun parseRooms(raw: String): List<Room> {
        val list = JSONArray(raw)
        return (0 until list.length()).map { parseRoom(list.getJSONObject(it)) }
    }

    private fun parseRoom(o: JSONObject): Room {
        val members = o.optJSONArray("members") ?: JSONArray()
        return Room(
            id = o.optString("id"),
            name = o.optString("name"),
            code = o.optString("code"),
            ownerId = o.optString("owner_id"),
            maxMembers = o.optInt("max_members"),
            subnet = o.optString("subnet"),
            members = (0 until members.length()).map {
                val m = members.getJSONObject(it)
                Member(
                    accountId = m.optString("account_id"),
                    nickname = m.optString("nickname"),
                    address = m.optString("address"),
                    owner = m.optBoolean("owner"),
                    online = m.optBoolean("online"),
                )
            },
        )
    }
}

/** A copy of the Go RoomsStatus. */
data class RoomsNetStatus(
    val state: Long,
    val label: String,
    val addresses: List<String>,
    val direct: Set<String>,
    val lastError: String,
) {
    companion object {
        fun from(s: RoomsStatus) = RoomsNetStatus(
            state = s.state,
            label = s.label,
            addresses = s.addresses.split(",").filter { it.isNotBlank() },
            direct = s.direct.split(",").filter { it.isNotBlank() }.toSet(),
            lastError = s.lastError,
        )

        /** Shown until the supervisor reports. */
        fun starting() = RoomsNetStatus(
            state = Mobile.RoomsConnecting,
            label = Mobile.roomsStateLabel(Mobile.RoomsConnecting),
            addresses = emptyList(),
            direct = emptySet(),
            lastError = "",
        )
    }
}

/**
 * The room network as the screen sees it. TunnelService is its only writer, as with
 * [Tunnel]: Android runs one VPN at a time, so the service holds either this or
 * Discord's tunnel.
 */
object RoomsNet {
    private val _status = MutableStateFlow<RoomsNetStatus?>(null)

    /** null while the room network is down. */
    val status: StateFlow<RoomsNetStatus?> = _status

    private val _error = MutableStateFlow<String?>(null)

    /** Why the last start failed. */
    val error: StateFlow<String?> = _error

    @Volatile
    var session: RoomsSession? = null
        internal set

    internal fun publish(status: RoomsNetStatus?) {
        _status.value = status
    }

    fun reportError(message: String?) {
        _error.value = message
    }

    /** Tells a running network about a room change made here. */
    fun refresh() {
        session?.refresh()
    }
}
