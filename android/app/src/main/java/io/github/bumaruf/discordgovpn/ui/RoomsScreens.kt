package io.github.bumaruf.discordgovpn.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.bumaruf.discordgovpn.Account
import io.github.bumaruf.discordgovpn.AccountInfo
import io.github.bumaruf.discordgovpn.AppLink
import io.github.bumaruf.discordgovpn.R
import io.github.bumaruf.discordgovpn.Room
import io.github.bumaruf.discordgovpn.RoomPreview
import io.github.bumaruf.discordgovpn.RoomsNet
import io.github.bumaruf.discordgovpn.RoomsNetStatus
import io.github.bumaruf.discordgovpn.mobile.Login
import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Runs a Go call, which blocks on the network, off the main thread. */
private suspend fun <T> io(block: () -> T): Result<T> = withContext(Dispatchers.IO) { runCatching(block) }

private const val CODE_LENGTH = 6
private val limits = listOf(2, 5, 8, 16, 32)
private const val ROOMS_POLL_MS = 10_000L

private fun cleanCode(code: String) = code.uppercase().filter { it in 'A'..'Z' || it in '0'..'9' }

private fun showCode(code: String) = cleanCode(code).let { if (it.length > 3) it.take(3) + "-" + it.drop(3) else it }

@Composable
fun RoomsTab(actions: ScreenActions) {
    val account by Account.info.collectAsStateWithLifecycle()
    val current = account
    if (current == null) LoginFlow(actions) else RoomsFlow(current, actions)
}

@Composable
private fun LoginFlow(actions: ScreenActions) {
    val link by Account.link.collectAsStateWithLifecycle()
    var email by rememberSaveable { mutableStateOf("") }
    var invite by rememberSaveable { mutableStateOf("") }
    var nickname by rememberSaveable { mutableStateOf("") }
    var server by rememberSaveable { mutableStateOf("") }
    var signup by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var waiting by remember { mutableStateOf<Login?>(null) }
    val scope = rememberCoroutineScope()

    // A room link stays until the account is in; an invite fills the signup.
    LaunchedEffect(link) {
        val l = link ?: return@LaunchedEffect
        if (l.kind == "signup") {
            invite = l.code
            server = l.server
            signup = true
            Account.linkShown()
        } else if (l.server.isNotBlank()) {
            server = l.server
        }
    }

    val login = waiting
    if (login != null) {
        LaunchedEffect(login) {
            io { login.await() }
                .onSuccess { Account.reload() }
                .onFailure { error = it.message }
            waiting = null
        }
        WaitingScreen(login, onCancel = {
            login.cancel()
            waiting = null
        })
        return
    }

    val submit: () -> Unit = submit@{
        if (busy) return@submit
        busy = true
        error = null
        scope.launch {
            io {
                Mobile.startLogin(server, email, if (signup) invite else "", if (signup) nickname else "", actions.deviceLabel())
            }
                .onSuccess { waiting = it }
                .onFailure { error = it.message }
            busy = false
        }
    }

    Screen(
        buttons = {
            PrimaryButton(
                stringResource(if (signup) R.string.signup_submit else R.string.login_submit),
                onClick = submit,
                enabled = !busy && email.isNotBlank() && (!signup || (invite.isNotBlank() && nickname.isNotBlank())),
            )
            OutlineButton(
                stringResource(if (signup) R.string.login_have_account else R.string.login_have_invite),
                onClick = { signup = !signup; error = null },
            )
        },
    ) {
        BrandHeader()
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(if (signup) R.string.signup_title else R.string.login_title), style = Type.heading, color = Tokens.foreground)
            Text(stringResource(if (signup) R.string.signup_intro else R.string.login_intro), style = Type.body, color = Tokens.mutedForeground)
        }
        Field(stringResource(R.string.field_email)) { label ->
            TextInput(
                email, { email = it.trim() }, label,
                modifier = Modifier.fillMaxWidth(),
                placeholder = "voce@exemplo.com",
                keyboardType = KeyboardType.Email,
                imeAction = if (signup) ImeAction.Next else ImeAction.Go,
                onDone = { if (!signup) submit() },
            )
        }
        if (signup) {
            Field(stringResource(R.string.field_invite)) { label ->
                TextInput(invite, { invite = it.trim() }, label, modifier = Modifier.fillMaxWidth(), mono = true, imeAction = ImeAction.Next)
            }
            Field(stringResource(R.string.field_nickname)) { label ->
                TextInput(nickname, { nickname = it.take(32) }, label, modifier = Modifier.fillMaxWidth(), onDone = submit)
            }
        }
        error?.let { Text(it, style = Type.small, color = Tokens.destructive) }
    }
}

@Composable
private fun WaitingScreen(login: Login, onCancel: () -> Unit) {
    Screen(buttons = { OutlineButton(stringResource(R.string.cancel), onClick = onCancel) }) {
        BrandHeader()
        PanelCard {
            Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Spinner()
                Text(stringResource(R.string.waiting_title), style = Type.cardTitle, color = Tokens.foreground)
                Text(
                    stringResource(R.string.waiting_intro, login.email),
                    style = Type.body,
                    color = Tokens.mutedForeground,
                    textAlign = TextAlign.Center,
                )
                Text(login.code, style = Type.mono.copy(fontSize = 36.sp, letterSpacing = 8.sp), color = Tokens.foreground)
                Text(stringResource(R.string.waiting_match), style = Type.small, color = Tokens.mutedForeground, textAlign = TextAlign.Center)
            }
        }
    }
}

private sealed interface Page {
    data object Home : Page
    data class Open(val id: String) : Page
    data object Create : Page
    data class Join(val code: String) : Page
}

@Composable
private fun RoomsFlow(account: AccountInfo, actions: ScreenActions) {
    val rooms by Account.rooms.collectAsStateWithLifecycle()
    val link by Account.link.collectAsStateWithLifecycle()
    var page by remember { mutableStateOf<Page>(Page.Home) }
    var loadError by remember { mutableStateOf<String?>(null) }

    // The desktop follows the server's events; here a poll while the tab shows is enough.
    LaunchedEffect(Unit) {
        while (true) {
            loadError = io { Account.refreshRooms() }.exceptionOrNull()?.message
            delay(ROOMS_POLL_MS)
        }
    }
    LaunchedEffect(link) {
        val l: AppLink = link ?: return@LaunchedEffect
        if (l.kind == "room") page = Page.Join(l.code)
        Account.linkShown()
    }

    val changed: (Room?) -> Unit = { room ->
        RoomsNet.refresh()
        page = room?.let { Page.Open(it.id) } ?: Page.Home
    }

    when (val p = page) {
        Page.Home -> RoomsHome(account, rooms, loadError, actions, onOpen = { page = Page.Open(it) }, onCreate = { page = Page.Create }, onJoin = { page = Page.Join("") })
        is Page.Open -> {
            val room = rooms?.firstOrNull { it.id == p.id }
            if (room == null) {
                LaunchedEffect(p) { page = Page.Home }
            } else {
                RoomPage(room, account, actions, onBack = { page = Page.Home }, onGone = { changed(null) })
            }
        }
        Page.Create -> CreatePage(onBack = { page = Page.Home }, onDone = changed)
        is Page.Join -> JoinPage(p.code, onBack = { page = Page.Home }, onDone = changed)
    }
}

@Composable
private fun RoomsHome(
    account: AccountInfo,
    rooms: List<Room>?,
    loadError: String?,
    actions: ScreenActions,
    onOpen: (String) -> Unit,
    onCreate: () -> Unit,
    onJoin: () -> Unit,
) {
    val net by RoomsNet.status.collectAsStateWithLifecycle()
    val netError by RoomsNet.error.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()

    Screen(
        buttons = {
            PrimaryButton(stringResource(R.string.room_create), onClick = onCreate)
            OutlineButton(stringResource(R.string.room_join), onClick = onJoin)
        },
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { BrandHeader() }
            Text(
                stringResource(R.string.logout),
                style = Type.small.copy(fontWeight = FontWeight.Medium),
                color = Tokens.mutedForeground,
                modifier = Modifier.clickable(role = Role.Button) {
                    actions.stopRooms()
                    scope.launch { io { Account.logout() } }
                },
            )
        }
        Text(stringResource(R.string.signed_in_as, account.nickname, account.email), style = Type.small, color = Tokens.mutedForeground)

        NetworkCard(net, netError, actions)

        loadError?.let { Text(it, style = Type.small, color = Tokens.destructive) }
        when {
            rooms == null -> Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Spinner()
                Text(stringResource(R.string.rooms_loading), style = Type.body, color = Tokens.mutedForeground)
            }
            rooms.isEmpty() -> InfoNote(stringResource(R.string.rooms_empty))
            else -> rooms.forEach { room -> RoomRow(room, account, net, onClick = { onOpen(room.id) }) }
        }
    }
}

@Composable
private fun NetworkCard(net: RoomsNetStatus?, error: String?, actions: ScreenActions) {
    PanelCard(spacing = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            when (net?.state) {
                null -> StatusDot(Tokens.mutedForeground.copy(alpha = 0.4f))
                Mobile.RoomsConnected -> StatusDot(Tokens.success, halo = true)
                Mobile.RoomsConnecting -> Spinner()
                else -> StatusDot(Tokens.warning)
            }
            Text(net?.label ?: stringResource(R.string.rooms_off_label), style = Type.cardTitle, color = Tokens.foreground)
        }
        Text(
            stringResource(if (net == null) R.string.rooms_off_detail else R.string.rooms_on_detail),
            style = Type.small,
            color = Tokens.mutedForeground,
        )
        (net?.lastError?.takeIf { it.isNotBlank() } ?: error)?.let { ErrorBox(it, at = 0, current = true) }
        if (net == null) {
            SecondaryButton(stringResource(R.string.rooms_on), onClick = actions::startRooms, modifier = Modifier.fillMaxWidth())
        } else {
            SecondaryButton(stringResource(R.string.rooms_off), onClick = actions::stopRooms, modifier = Modifier.fillMaxWidth())
        }
    }
}

@Composable
private fun RoomRow(room: Room, account: AccountInfo, net: RoomsNetStatus?, onClick: () -> Unit) {
    val online = room.members.count { it.online }
    val me = room.members.firstOrNull { it.accountId == account.id }
    PanelCard(spacing = 6.dp, modifier = Modifier.clickable(role = Role.Button, onClick = onClick)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            StatusDot(if (net?.state == Mobile.RoomsConnected && online > 1) Tokens.success else Tokens.mutedForeground.copy(alpha = 0.4f))
            Text(room.name, style = Type.cardTitle, color = Tokens.foreground, modifier = Modifier.weight(1f))
            Text(stringResource(R.string.room_online, online, room.members.size), style = Type.small, color = Tokens.mutedForeground)
        }
        me?.let { Text(it.address, style = Type.mono, color = Tokens.mutedForeground) }
    }
}

@Composable
private fun RoomPage(room: Room, account: AccountInfo, actions: ScreenActions, onBack: () -> Unit, onGone: () -> Unit) {
    val net by RoomsNet.status.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    var confirming by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val owner = room.ownerId == account.id
    val link = remember(room.code) { Mobile.roomLink(room.code).ifBlank { showCode(room.code) } }

    Screen(
        buttons = {
            OutlineButton(
                stringResource(
                    when {
                        confirming -> R.string.confirm_again
                        owner -> R.string.room_delete
                        else -> R.string.room_leave
                    },
                ),
                onClick = {
                    if (!confirming) {
                        confirming = true
                    } else {
                        scope.launch {
                            io { if (owner) Account.deleteRoom(room.id) else Account.leaveRoom(room.id) }
                                .onSuccess { io { Account.refreshRooms() }; onGone() }
                                .onFailure { error = it.message; confirming = false }
                        }
                    }
                },
            )
        },
    ) {
        BackLink(onBack)
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(room.name, style = Type.heading, color = Tokens.foreground)
            Text(room.subnet, style = Type.mono, color = Tokens.mutedForeground)
        }

        PanelCard(spacing = 12.dp) {
            Text(stringResource(R.string.room_code), style = Type.label, color = Tokens.mutedForeground)
            Text(showCode(room.code), style = Type.mono.copy(fontSize = 28.sp, letterSpacing = 6.sp), color = Tokens.foreground)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                SecondaryButton(stringResource(R.string.copy), onClick = { actions.copy(link) }, modifier = Modifier.weight(1f))
                SecondaryButton(stringResource(R.string.share), onClick = { actions.share(link) }, modifier = Modifier.weight(1f))
            }
        }

        PanelCard(spacing = 14.dp) {
            Text(stringResource(R.string.room_members, room.members.size, room.maxMembers), style = Type.label, color = Tokens.mutedForeground)
            room.members.forEach { m ->
                val mine = m.accountId == account.id
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    StatusDot(if (m.online) Tokens.success else Tokens.mutedForeground.copy(alpha = 0.4f))
                    Column(Modifier.weight(1f)) {
                        Text(
                            m.nickname + if (mine) " " + stringResource(R.string.member_you) else "",
                            style = Type.body,
                            color = Tokens.foreground,
                        )
                        Text(m.address, style = Type.mono, color = Tokens.mutedForeground)
                    }
                    val tag = when {
                        m.owner -> stringResource(R.string.member_owner)
                        mine || !m.online || net?.state != Mobile.RoomsConnected -> null
                        m.accountId in net!!.direct -> stringResource(R.string.member_direct)
                        else -> stringResource(R.string.member_relay)
                    }
                    tag?.let { Badge(it) }
                }
            }
        }
        if (net == null) InfoNote(stringResource(R.string.room_network_off))
        error?.let { Text(it, style = Type.small, color = Tokens.destructive) }
    }
}

@Composable
private fun CreatePage(onBack: () -> Unit, onDone: (Room) -> Unit) {
    var name by rememberSaveable { mutableStateOf("") }
    var max by rememberSaveable { mutableStateOf(5) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    val submit: () -> Unit = submit@{
        if (busy || name.isBlank()) return@submit
        busy = true
        scope.launch {
            io { Account.createRoom(name, max) }
                .onSuccess { room -> io { Account.refreshRooms() }; onDone(room) }
                .onFailure { error = it.message }
            busy = false
        }
    }

    Screen(buttons = { PrimaryButton(stringResource(R.string.room_create), onClick = submit, enabled = !busy && name.isNotBlank()) }) {
        BackLink(onBack)
        Text(stringResource(R.string.room_create_title), style = Type.heading, color = Tokens.foreground)
        Field(stringResource(R.string.field_room_name)) { label ->
            TextInput(name, { name = it.take(40) }, label, modifier = Modifier.fillMaxWidth(), onDone = submit)
        }
        Field(stringResource(R.string.field_room_limit)) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                limits.forEach { n -> Chip(n.toString(), selected = n == max, onClick = { max = n }) }
            }
        }
        error?.let { Text(it, style = Type.small, color = Tokens.destructive) }
    }
}

@Composable
private fun JoinPage(initial: String, onBack: () -> Unit, onDone: (Room) -> Unit) {
    var code by rememberSaveable(initial) { mutableStateOf(cleanCode(initial).take(CODE_LENGTH)) }
    var preview by remember { mutableStateOf<RoomPreview?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(code) {
        preview = null
        error = null
        if (code.length != CODE_LENGTH) return@LaunchedEffect
        io { Account.previewRoom(showCode(code)) }
            .onSuccess { preview = it }
            .onFailure { error = it.message }
    }
    val full = preview?.let { it.members >= it.maxMembers } == true
    val submit: () -> Unit = submit@{
        if (busy || preview == null || full) return@submit
        busy = true
        scope.launch {
            io { Account.joinRoom(showCode(code)) }
                .onSuccess { room -> io { Account.refreshRooms() }; onDone(room) }
                .onFailure { error = it.message }
            busy = false
        }
    }

    Screen(buttons = { PrimaryButton(stringResource(R.string.room_join_submit), onClick = submit, enabled = !busy && preview != null && !full) }) {
        BackLink(onBack)
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.room_join), style = Type.heading, color = Tokens.foreground)
            Text(stringResource(R.string.room_join_intro), style = Type.body, color = Tokens.mutedForeground)
        }
        Field(stringResource(R.string.room_code)) { label ->
            TextInput(
                showCode(code), { code = cleanCode(it).take(CODE_LENGTH) }, label,
                modifier = Modifier.fillMaxWidth(),
                placeholder = "K7Q-4MX",
                mono = true,
                keyboardType = KeyboardType.Ascii,
                onDone = submit,
            )
        }
        preview?.let { p ->
            PanelCard(spacing = 4.dp) {
                Text(p.name, style = Type.cardTitle, color = Tokens.foreground)
                Text(
                    stringResource(R.string.room_preview, p.ownerNickname, p.members, p.maxMembers) +
                        if (full) " · " + stringResource(R.string.room_full) else "",
                    style = Type.small,
                    color = Tokens.mutedForeground,
                )
            }
        }
        error?.let { Text(it, style = Type.small, color = Tokens.destructive) }
    }
}

@Composable
private fun Field(label: String, input: @Composable (String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(label, style = Type.label, color = Tokens.foreground)
        input(label)
    }
}

@Composable
private fun BackLink(onBack: () -> Unit) {
    Text(
        "← " + stringResource(R.string.back),
        style = Type.small.copy(fontWeight = FontWeight.Medium),
        color = Tokens.mutedForeground,
        modifier = Modifier.clickable(role = Role.Button, onClick = onBack),
    )
}

@Composable
private fun Chip(text: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .widthIn(min = 44.dp)
            .height(36.dp)
            .clip(Tokens.radius)
            .background(if (selected) Tokens.foreground else Tokens.card)
            .border(1.dp, Tokens.input, Tokens.radius)
            .clickable(role = Role.RadioButton, onClick = onClick)
            .padding(horizontal = 10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = Type.mono, color = if (selected) Tokens.primaryForeground else Tokens.mutedForeground)
    }
}

@Composable
private fun Badge(text: String) {
    Text(
        text,
        style = Type.small,
        color = Tokens.mutedForeground,
        modifier = Modifier
            .clip(CircleShape)
            .border(1.dp, Tokens.border, CircleShape)
            .padding(horizontal = 8.dp, vertical = 2.dp),
    )
}
