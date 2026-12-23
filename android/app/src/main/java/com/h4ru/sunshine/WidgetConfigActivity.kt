package com.h4ru.sunshine

import android.app.Activity
import android.appwidget.AppWidgetManager
import android.content.Context
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** The devices chosen for a widget. Widgets without a choice follow the default device. */
object WidgetDevice {
    private fun prefs(ctx: Context) = ctx.getSharedPreferences("widgets", Context.MODE_PRIVATE)
    fun isSet(ctx: Context, widget: Int) = prefs(ctx).contains("$widget")
    fun of(ctx: Context, widget: Int): List<String> = prefs(ctx).getString("$widget", "")!!.split(",").filter { it.isNotEmpty() }
    fun set(ctx: Context, widget: Int, devices: List<String>) = prefs(ctx).edit().putString("$widget", devices.joinToString(",")).apply()
    fun forget(ctx: Context, widgets: IntArray) = prefs(ctx).edit().apply { widgets.forEach { remove("$it") } }.apply()
}

/** The widget's own settings: opens when it is placed, and later by holding the widget on the home screen. */
class WidgetConfigActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val widget = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        val result = Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
        setResult(Activity.RESULT_CANCELED, result) // backing out does not place the widget
        if (widget == AppWidgetManager.INVALID_APPWIDGET_ID) return finish()

        fun done(devices: List<String>) {
            WidgetDevice.set(this, widget, devices)
            setResult(Activity.RESULT_OK, result)
            PowerWidget.updateAll(this)
            RelayJob.refresh(this)
            finish()
        }

        // A new widget with one device: nothing to choose.
        if (Repo.cachedAll().size == 1 && !WidgetDevice.isSet(this, widget)) return done(emptyList())
        enableEdgeToEdge()
        val max = PowerWidget.maxDevices(this, widget)
        val before = WidgetDevice.of(this, widget)
        setContent { SunshineTheme { WidgetSettings(max, before, save = { done(it) }, close = { finish() }) } }
    }
}

@Composable
private fun WidgetSettings(max: Int, before: List<String>, save: (List<String>) -> Unit, close: () -> Unit) {
    val p = LocalPalette.current
    var devices by remember { mutableStateOf(Repo.cachedAll()) }
    var chosen by remember { mutableStateOf(before.toSet().ifEmpty { setOf(Repo.defaultId()) }) }
    // A device added since the app was last open.
    LaunchedEffect(Unit) { Repo.refresh(); devices = Repo.cachedAll() }
    val picked = devices.map { it.id }.filter { it in chosen } // in the order of the app; without devices that are gone

    Surface(color = p.bg, modifier = Modifier.fillMaxSize()) {
        Column(
            Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                IconButton(onClick = close, modifier = Modifier.semantics { contentDescription = "뒤로" }) {
                    Icon(painterResource(R.drawable.ic_back), null, tint = p.text)
                }
                Text("위젯 설정", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = p.text)
            }
            Column(Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(p.card).padding(vertical = 16.dp)) {
                Text("보여 줄 기기", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = p.text, modifier = Modifier.padding(horizontal = 20.dp))
                Text(
                    if (max > 1) "이 크기에는 ${max}대까지 넣을 수 있어요." else "이 크기에는 한 대만 넣을 수 있어요. 여러 대는 2x2나 4x2 위젯을 써 주세요.",
                    fontSize = 13.sp, color = p.muted, modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp),
                )
                for (d in devices) {
                    val on = d.id in chosen
                    val enabled = on || max == 1 || picked.size < max
                    val row = if (max == 1) Modifier.selectable(on, role = Role.RadioButton) { chosen = setOf(d.id) }
                    else Modifier.toggleable(on, enabled = enabled, role = Role.Checkbox) { chosen = if (it) chosen + d.id else chosen - d.id }
                    Row(
                        Modifier.fillMaxWidth().then(row).padding(horizontal = 20.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (max == 1) RadioButton(selected = on, onClick = null)
                        else Checkbox(checked = on, onCheckedChange = null, enabled = enabled)
                        Spacer(Modifier.width(12.dp))
                        Text(d.name, fontSize = 15.sp, color = if (enabled) p.text else p.muted)
                    }
                }
            }
            BigButton("저장", p.primary, p.onPrimary, Modifier.fillMaxWidth().height(52.dp), enabled = picked.isNotEmpty()) {
                // The only device is saved as "the default one", which survives a relay update that gives it an id.
                save(if (devices.size == 1) emptyList() else picked)
            }
        }
    }
}
