package io.github.bumaruf.discordgovpn.ui

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.bumaruf.discordgovpn.Account
import io.github.bumaruf.discordgovpn.R
import io.github.bumaruf.discordgovpn.mobile.Login
import io.github.bumaruf.discordgovpn.mobile.LoginLink
import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Runs a Go call, which blocks on the network, off the main thread. */
private suspend fun <T> io(block: () -> T): Result<T> = withContext(Dispatchers.IO) { runCatching(block) }

/**
 * Email login, signup with an invite code, or a login QR the PC shows; the session then
 * leases Discord's tunnel.
 */
@Composable
fun LoginScreen(actions: ScreenActions, onBack: () -> Unit) {
    var email by rememberSaveable { mutableStateOf("") }
    var invite by rememberSaveable { mutableStateOf("") }
    var nickname by rememberSaveable { mutableStateOf("") }
    var signup by rememberSaveable { mutableStateOf(false) }
    var scanning by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var redeeming by remember { mutableStateOf(false) }
    var waiting by remember { mutableStateOf<Login?>(null) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current

    val redeem: (LoginLink) -> Unit = { link ->
        redeeming = true
        error = null
        scope.launch {
            io { Account.redeemLoginQR(link, actions.deviceLabel()) }.onFailure { error = it.message }
            redeeming = false
        }
    }
    // A link from outside the app waits for the person: any web page can open one.
    var opened by rememberSaveable { mutableStateOf<String?>(null) }
    val link by Account.loginLink.collectAsStateWithLifecycle()
    LaunchedEffect(link) {
        val raw = Account.takeLoginLink() ?: return@LaunchedEffect
        runCatching { Mobile.parseOpenedLoginLink(raw) }
            .onSuccess { opened = raw; error = null }
            .onFailure { opened = null; error = it.message }
    }

    val cameraDenied = stringResource(R.string.qr_camera_denied)
    val cameraPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) scanning = true else error = cameraDenied
    }
    val scan = {
        error = null
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            scanning = true
        } else {
            cameraPermission.launch(Manifest.permission.CAMERA)
        }
    }

    if (scanning) {
        QrScannerScreen(
            onRead = { raw ->
                scanning = false
                runCatching { Mobile.parseLoginLink(raw) }.onSuccess(redeem).onFailure { error = it.message }
            },
            onCancel = { scanning = false },
        )
        return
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

    val idle = !busy && !redeeming
    val ready = email.isNotBlank() && (!signup || (invite.isNotBlank() && nickname.isNotBlank()))
    val submit: () -> Unit = submit@{
        if (!idle || !ready) return@submit
        busy = true
        error = null
        scope.launch {
            io {
                Mobile.startLogin(
                    Mobile.defaultServer(),
                    email,
                    if (signup) invite else "",
                    if (signup) nickname else "",
                    actions.deviceLabel(),
                )
            }
                .onSuccess { waiting = it }
                .onFailure { error = it.message }
            busy = false
        }
    }

    opened?.takeIf { !redeeming }?.let { raw ->
        val target = remember(raw) { Mobile.parseOpenedLoginLink(raw) }
        Prompt(
            title = stringResource(R.string.link_confirm_title, target.host),
            text = stringResource(R.string.link_confirm_text),
            confirm = stringResource(R.string.link_confirm),
            onConfirm = { opened = null; redeem(target) },
            onDismiss = { opened = null },
            dismiss = stringResource(R.string.cancel),
        )
    }

    Screen(
        buttons = {
            PrimaryButton(
                stringResource(if (signup) R.string.signup_submit else R.string.login_submit),
                onClick = submit,
                enabled = idle && ready,
            )
            if (!signup) OutlineButton(stringResource(R.string.qr_read), onClick = scan, enabled = idle)
            OutlineButton(
                stringResource(if (signup) R.string.login_have_account else R.string.login_have_invite),
                onClick = { signup = !signup; error = null },
            )
        },
    ) {
        Text(
            "← " + stringResource(R.string.back),
            style = Type.small.copy(fontWeight = FontWeight.Medium),
            color = Tokens.mutedForeground,
            modifier = Modifier.clickable(role = Role.Button, onClick = onBack),
        )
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
                onDone = submit,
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
        if (redeeming) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Spinner()
                Text(stringResource(R.string.signing_in), style = Type.small, color = Tokens.mutedForeground)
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
            Column(
                Modifier.fillMaxWidth(),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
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

@Composable
private fun Field(label: String, input: @Composable (String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Text(label, style = Type.label, color = Tokens.foreground)
        input(label)
    }
}
