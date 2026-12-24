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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.bumaruf.discordgovpn.Account
import io.github.bumaruf.discordgovpn.R
import io.github.bumaruf.discordgovpn.mobile.CodeRefusal
import io.github.bumaruf.discordgovpn.mobile.Login
import io.github.bumaruf.discordgovpn.mobile.LoginLink
import io.github.bumaruf.discordgovpn.mobile.Mobile
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Runs a Go call, which blocks on the network, off the main thread. */
private suspend fun <T> io(block: () -> T): Result<T> = withContext(Dispatchers.IO) { runCatching(block) }

/**
 * The email, the access key when it has no account yet and the code that arrives in it, or a
 * login QR the PC shows; the session then leases Discord's tunnel. confirmed is an opened link
 * the person agreed to, which takes over from the reader or the code. connectError is why the
 * last connection failed. onBack is null on a phone without any access, where this is the first
 * screen and also takes a .conf.
 */
@Composable
fun LoginScreen(
    actions: ScreenActions,
    connectError: String?,
    confirmed: LoginLink?,
    onConfirmedTaken: () -> Unit,
    onBack: (() -> Unit)?,
) {
    var email by rememberSaveable { mutableStateOf("") }
    var key by rememberSaveable { mutableStateOf("") }
    // The email the key was asked for: another one may have an account.
    var keyFor by rememberSaveable { mutableStateOf("") }
    val keyAsked = keyFor.isNotEmpty() && email == keyFor
    var scanning by rememberSaveable { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    val redeeming by Account.redeeming.collectAsStateWithLifecycle()
    val sent by Account.login.collectAsStateWithLifecycle()
    val scope = rememberCoroutineScope()
    val context = LocalContext.current

    val redeem: (LoginLink) -> Unit = { link ->
        error = null
        scope.launch { Account.redeemLoginQR(link, actions.deviceLabel()).onFailure { error = it.message } }
    }
    LaunchedEffect(confirmed) {
        val link = confirmed ?: return@LaunchedEffect
        onConfirmedTaken()
        scanning = false
        Account.login.value = null
        redeem(link)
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

    val idle = !busy && !redeeming
    val send: () -> Unit = {
        busy = true
        error = null
        scope.launch {
            io { Mobile.startLogin(Mobile.defaultServer(), email, if (keyAsked) key else "", actions.deviceLabel()) }
                .onSuccess { login ->
                    if (login.keyRequired) {
                        keyFor = login.email
                        Account.login.value = null
                    } else {
                        Account.login.value = login
                    }
                }
                .onFailure { error = it.message }
            busy = false
        }
    }

    sent?.let { login ->
        CodeScreen(
            login,
            sending = busy,
            sendError = error,
            onType = { error = null },
            onResend = send,
            onBack = {
                Account.login.value = null
                error = null
            },
        )
        return
    }

    val ready = email.isNotBlank() && (!keyAsked || key.isNotBlank())
    val submit: () -> Unit = { if (idle && ready) send() }

    Screen(
        buttons = {
            PrimaryButton(stringResource(R.string.login_submit), onClick = submit, enabled = idle && ready)
            OutlineButton(stringResource(R.string.qr_read), onClick = scan, enabled = idle)
        },
    ) {
        if (onBack == null) {
            BrandHeader()
        } else {
            Text(
                "← " + stringResource(R.string.back),
                style = Type.small.copy(fontWeight = FontWeight.Medium),
                color = Tokens.mutedForeground,
                modifier = Modifier.clickable(role = Role.Button, onClick = onBack),
            )
        }
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(if (keyAsked) R.string.signup_title else R.string.login_title), style = Type.heading, color = Tokens.foreground)
            Text(stringResource(if (keyAsked) R.string.signup_intro else R.string.login_intro), style = Type.body, color = Tokens.mutedForeground)
        }
        Field(stringResource(R.string.field_email)) { label ->
            TextInput(
                email, { email = it.trim() }, label,
                modifier = Modifier.fillMaxWidth(),
                placeholder = "voce@exemplo.com",
                keyboardType = KeyboardType.Email,
                imeAction = if (keyAsked) ImeAction.Next else ImeAction.Go,
                onDone = submit,
            )
        }
        if (keyAsked) {
            Field(stringResource(R.string.field_key)) { label ->
                TextInput(key, { key = it }, label, modifier = Modifier.fillMaxWidth(), mono = true, onDone = submit)
            }
            Text(stringResource(R.string.key_hint), style = Type.small, color = Tokens.mutedForeground)
        }
        if (redeeming) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Spinner()
                Text(stringResource(R.string.signing_in), style = Type.small, color = Tokens.mutedForeground)
            }
        }
        (error ?: connectError)?.let { Text(it, style = Type.small, color = Tokens.destructive) }
        if (onBack == null) {
            Row {
                Text(stringResource(R.string.conf_prompt) + " ", style = Type.small, color = Tokens.mutedForeground)
                Text(
                    stringResource(R.string.conf_use),
                    style = Type.small.copy(fontWeight = FontWeight.Medium),
                    color = Tokens.foreground,
                    modifier = Modifier.clickable(role = Role.Button, onClick = actions::pickConf),
                )
            }
            ErrorReportsRow()
        }
    }
}

private const val CODE_LENGTH = 6
private const val RESEND_WAIT_SECONDS = 30

@Composable
private fun CodeScreen(login: Login, sending: Boolean, sendError: String?, onType: () -> Unit, onResend: () -> Unit, onBack: () -> Unit) {
    // Each email has a code of its own, typed from nothing.
    var code by remember(login) { mutableStateOf("") }
    var checking by remember(login) { mutableStateOf(false) }
    var refusal by remember(login) { mutableStateOf<CodeRefusal?>(null) }
    var wait by remember(login) { mutableIntStateOf(RESEND_WAIT_SECONDS) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(login) {
        while (wait > 0) {
            delay(1000)
            wait--
        }
    }

    val type: (String) -> Unit = { text ->
        code = text.filter { it in '0'..'9' }.take(CODE_LENGTH)
        refusal = null
        onType()
        if (code.length == CODE_LENGTH) {
            checking = true
            scope.launch {
                // With the right code, the account takes this screen's place.
                refusal = Account.enterCode(login, code)
                code = ""
                checking = false
            }
        }
    }

    Screen(
        buttons = {
            OutlineButton(
                if (wait > 0) stringResource(R.string.code_resend_in, wait) else stringResource(R.string.code_resend),
                onClick = onResend,
                enabled = wait == 0 && !sending && !checking,
            )
            OutlineButton(stringResource(R.string.code_other_email), onClick = onBack, enabled = !checking && !sending)
        },
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.code_title), style = Type.heading, color = Tokens.foreground)
            Text(stringResource(R.string.code_intro, login.email), style = Type.body, color = Tokens.mutedForeground)
        }
        val error = sendError ?: refusal?.reason
        CodeInput(
            code, type, stringResource(R.string.code_label), CODE_LENGTH,
            enabled = !checking && refusal?.over != true,
            invalid = error != null,
        )
        if (checking) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Spinner()
                Text(stringResource(R.string.code_checking), style = Type.small, color = Tokens.mutedForeground)
            }
        } else {
            Text(
                error ?: stringResource(R.string.code_spam),
                style = Type.small,
                color = if (error == null) Tokens.mutedForeground else Tokens.destructive,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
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
