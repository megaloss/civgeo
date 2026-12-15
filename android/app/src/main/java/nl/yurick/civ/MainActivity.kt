package nl.yurick.civ

import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.lifecycle.viewmodel.compose.viewModel
import nl.yurick.civ.ui.AuthScreen
import nl.yurick.civ.ui.GameViewModel
import nl.yurick.civ.ui.SettingsScreen
import nl.yurick.civ.ui.WorldMapScreen
import nl.yurick.civ.ui.theme.CivGeoTheme

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        setContent {
            CivGeoTheme {
                val vm: GameViewModel = viewModel()
                val state by vm.state.collectAsState()

                when {
                    !state.isLoggedIn -> AuthScreen(
                        state = state,
                        onSubmit = vm::authenticate,
                    )
                    state.showSettings -> SettingsScreen(
                        state = state,
                        viewModel = vm,
                    )
                    else -> WorldMapScreen(
                        state = state,
                        viewModel = vm,
                    )
                }

                state.availableUpdate?.let { update ->
                    AlertDialog(
                        onDismissRequest = vm::dismissUpdateDialog,
                        title = { Text("Update Available") },
                        text = {
                            Text(
                                "CivGeo v${update.versionName} (build ${update.versionCode}) is available.\n" +
                                    "Installed: v${BuildConfig.VERSION_NAME} (build ${BuildConfig.VERSION_CODE}).",
                            )
                        },
                        confirmButton = {
                            Button(
                                onClick = {
                                    val url = update.resolveDownloadUrl(state.serverUrl)
                                    val intent = Intent(Intent.ACTION_VIEW, Uri.parse(url))
                                    runCatching { startActivity(intent) }
                                    vm.dismissUpdateDialog()
                                },
                            ) {
                                Text("Download Update")
                            }
                        },
                        dismissButton = {
                            TextButton(onClick = vm::dismissUpdateDialog) {
                                Text("Later")
                            }
                        },
                    )
                }
            }
        }
    }
}
