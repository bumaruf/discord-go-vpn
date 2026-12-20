package io.github.bumaruf.discordgovpn.ui

import androidx.activity.compose.BackHandler
import androidx.camera.core.ImageAnalysis
import androidx.camera.mlkit.vision.MlKitAnalyzer
import androidx.camera.view.CameraController
import androidx.camera.view.LifecycleCameraController
import androidx.camera.view.PreviewView
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.mlkit.vision.barcode.BarcodeScannerOptions
import com.google.mlkit.vision.barcode.BarcodeScanning
import com.google.mlkit.vision.barcode.common.Barcode
import io.github.bumaruf.discordgovpn.R

/** The camera reading the login QR the PC shows; onRead gets the first QR's text, once. */
@Composable
fun QrScannerScreen(onRead: (String) -> Unit, onCancel: () -> Unit) {
    BackHandler(onBack = onCancel)
    Screen(buttons = { OutlineButton(stringResource(R.string.cancel), onClick = onCancel) }) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(stringResource(R.string.qr_title), style = Type.heading, color = Tokens.foreground)
            Text(stringResource(R.string.qr_intro), style = Type.body, color = Tokens.mutedForeground)
        }
        QrCamera(
            onRead,
            Modifier
                .fillMaxWidth()
                .aspectRatio(1f)
                .clip(Tokens.radius)
                .border(1.dp, Tokens.border, Tokens.radius),
        )
    }
}

@Composable
private fun QrCamera(onRead: (String) -> Unit, modifier: Modifier) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val read by rememberUpdatedState(onRead)
    val controller = remember {
        LifecycleCameraController(context).apply { setEnabledUseCases(CameraController.IMAGE_ANALYSIS) }
    }

    DisposableEffect(lifecycleOwner) {
        val scanner = BarcodeScanning.getClient(
            BarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build(),
        )
        val main = ContextCompat.getMainExecutor(context)
        var done = false
        controller.setImageAnalysisAnalyzer(
            main,
            MlKitAnalyzer(listOf(scanner), ImageAnalysis.COORDINATE_SYSTEM_ORIGINAL, main) { result ->
                val raw = result.getValue(scanner)?.firstNotNullOfOrNull { it.rawValue }
                if (raw != null && !done) {
                    done = true
                    read(raw)
                }
            },
        )
        controller.bindToLifecycle(lifecycleOwner)
        onDispose {
            controller.unbind()
            controller.clearImageAnalysisAnalyzer()
            scanner.close()
        }
    }

    AndroidView(
        factory = { PreviewView(it).apply { this.controller = controller } },
        modifier = modifier,
    )
}
