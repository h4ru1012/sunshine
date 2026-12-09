package com.h4ru.sunshine

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/** Design B ("카드 대시보드") colors, light and dark. */
data class Palette(
    val bg: Color,
    val card: Color,
    val text: Color,
    val muted: Color,
    val line: Color,
    val danger: Color,
    val onDanger: Color,
    val ok: Color,
    val okBg: Color,
    val offBg: Color,
    val warnBg: Color,
    val warnText: Color,
    val warnSub: Color,
    val primary: Color,
    val onPrimary: Color,
    val errorBg: Color,
    val errorText: Color,
)

val LightPalette = Palette(
    bg = Color(0xFFF3F4F6), card = Color.White, text = Color(0xFF111827), muted = Color(0xFF6B7280),
    line = Color(0xFFE5E7EB), danger = Color(0xFFDC2626), onDanger = Color.White,
    ok = Color(0xFF15803D), okBg = Color(0xFFDCFCE7), offBg = Color(0xFFE5E7EB),
    warnBg = Color(0xFFFEF3C7), warnText = Color(0xFF78350F), warnSub = Color(0xFF92400E),
    primary = Color(0xFF111827), onPrimary = Color.White,
    errorBg = Color(0xFFFEE2E2), errorText = Color(0xFF991B1B),
)

val DarkPalette = Palette(
    bg = Color(0xFF0B0F17), card = Color(0xFF161B26), text = Color(0xFFF3F4F6), muted = Color(0xFF9CA3AF),
    line = Color(0xFF262D3A), danger = Color(0xFFEF4444), onDanger = Color.White,
    ok = Color(0xFF4ADE80), okBg = Color(0xFF12301F), offBg = Color(0xFF262D3A),
    warnBg = Color(0xFF33270E), warnText = Color(0xFFFCD34D), warnSub = Color(0xFFFBBF24),
    primary = Color(0xFFF3F4F6), onPrimary = Color(0xFF111827),
    errorBg = Color(0xFF3B1414), errorText = Color(0xFFFCA5A5),
)

val LocalPalette = staticCompositionLocalOf { LightPalette }

@Composable
fun SunshineTheme(content: @Composable () -> Unit) {
    val dark = isSystemInDarkTheme()
    val p = if (dark) DarkPalette else LightPalette
    val scheme = if (dark) {
        darkColorScheme(primary = p.primary, onPrimary = p.onPrimary, background = p.bg, surface = p.card,
            onBackground = p.text, onSurface = p.text, surfaceContainerHigh = p.card, surfaceContainerLow = p.card)
    } else {
        lightColorScheme(primary = p.primary, onPrimary = p.onPrimary, background = p.bg, surface = p.card,
            onBackground = p.text, onSurface = p.text, surfaceContainerHigh = p.card, surfaceContainerLow = p.card)
    }
    CompositionLocalProvider(LocalPalette provides p) {
        MaterialTheme(colorScheme = scheme, content = content)
    }
}
