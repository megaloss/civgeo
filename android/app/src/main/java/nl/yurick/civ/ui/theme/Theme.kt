package nl.yurick.civ.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val CivLightColors = lightColorScheme(
    primary = Color(0xFF2E7D32),
    onPrimary = Color.White,
    secondary = Color(0xFFC89B3C),
    onSecondary = Color(0xFF1F1B13),
    background = Color(0xFFF6F1E6),
    surface = Color(0xFFFFFBF2),
    onBackground = Color(0xFF1E221D),
    onSurface = Color(0xFF1E221D),
    error = Color(0xFFB3261E),
)

@Composable
fun CivGeoTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = CivLightColors,
        content = content,
    )
}
