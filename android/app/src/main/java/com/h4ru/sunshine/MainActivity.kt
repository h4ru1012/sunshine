package com.h4ru.sunshine

import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

const val ACTION_WAKE = "com.h4ru.sunshine.WAKE"
const val ACTION_SHUTDOWN = "com.h4ru.sunshine.SHUTDOWN"
const val ACTION_RESTART = "com.h4ru.sunshine.RESTART"
const val ACTION_SCHEDULE_30 = "com.h4ru.sunshine.SCHEDULE_30"
const val ACTION_CANCEL = "com.h4ru.sunshine.CANCEL"

/** Private alias of MainActivity (not exported): the only way in for the actions above, so other apps can't send them. */
private const val COMMAND_ENTRY = "com.h4ru.sunshine.CommandEntry"

fun commandIntent(ctx: Context, action: String): Intent =
    Intent(action).setClassName(ctx.packageName, COMMAND_ENTRY)

class MainActivity : ComponentActivity() {
    private var pendingAction by mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        // Only for a real launch: not when Android rebuilds the screen (rotation) or reopens it from recents.
        if (savedInstanceState == null) pendingAction = commandOf(intent)
        setContent {
            SunshineTheme {
                App(pendingAction) { pendingAction = null }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        commandOf(intent)?.let { pendingAction = it }
    }

    private fun commandOf(i: Intent?): String? = i
        ?.takeIf { it.component?.className == COMMAND_ENTRY }
        ?.takeIf { it.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0 }
        ?.action
}

private val timeFmt = DateTimeFormatter.ofPattern("HH:mm").withZone(ZoneId.systemDefault())

private fun fmtDuration(seconds: Long): String {
    val d = Duration.ofSeconds(seconds.coerceAtLeast(0))
    val days = d.toDays()
    val h = d.toHours() % 24
    val m = d.toMinutes() % 60
    return when {
        days > 0 -> "${days}일 ${h}시간"
        h > 0 -> "${h}시간 ${m}분"
        else -> "${m}분"
    }
}

private fun fmtAgo(t: Instant?): String {
    if (t == null) return "-"
    val s = Duration.between(t, Instant.now()).seconds
    return if (s < 10) "방금" else if (s < 60) "${s}초 전" else "${s / 60}분 전"
}

private enum class Confirm(val title: String, val body: String, val button: String, val cmd: Command) {
    Shutdown("PC를 끌까요?", "5초 뒤에 꺼져요. 저장 안 한 작업은 사라져요.", "끄기", Command.Shutdown),
    Restart("PC를 재시작할까요?", "5초 뒤에 재시작해요. 저장 안 한 작업은 사라져요.", "재시작", Command.Restart),
    Sleep("PC를 절전할까요?", "켜기 버튼으로 다시 깨울 수 있어요.", "절전", Command.Sleep),
}

@Composable
private fun App(pendingAction: String?, consumeAction: () -> Unit) {
    val cfg by Repo.config.collectAsState()
    var showSettings by remember { mutableStateOf(false) }
    val p = LocalPalette.current
    // Commands are handled on the home screen.
    LaunchedEffect(pendingAction) { if (pendingAction != null) showSettings = false }

    Surface(color = p.bg, modifier = Modifier.fillMaxSize()) {
        when {
            cfg == null -> SetupScreen()
            showSettings -> {
                BackHandler { showSettings = false }
                SettingsScreen(cfg!!) { showSettings = false }
            }
            else -> HomeScreen(cfg!!, pendingAction, consumeAction) { showSettings = true }
        }
    }
}

@Composable
private fun rememberImporter(onDone: (String?) -> Unit): () -> Unit {
    val ctx = LocalContext.current
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        val err = try {
            val text = ctx.contentResolver.openInputStream(uri)!!.use { it.readBytes().toString(Charsets.UTF_8) }
            Repo.setConfig(SunshineConfig.parse(text))
            null
        } catch (e: Exception) {
            e.message ?: "가져오지 못했어요."
        }
        onDone(err)
    }
    return { launcher.launch(arrayOf("application/json", "application/octet-stream", "text/plain", "*/*")) }
}

@Composable
private fun SetupScreen() {
    val p = LocalPalette.current
    var error by remember { mutableStateOf<String?>(null) }
    val import = rememberImporter { error = it }
    Column(
        Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(24.dp),
        verticalArrangement = Arrangement.Center,
    ) {
        Text("Sunshine", fontSize = 28.sp, fontWeight = FontWeight.ExtraBold, color = p.text)
        Spacer(Modifier.height(8.dp))
        Text("폰으로 PC를 켜고 꺼요.\nPC에서 만든 설정 파일(sunshine-setup.json)을 가져와 주세요.",
            fontSize = 15.sp, color = p.muted, lineHeight = 22.sp)
        Spacer(Modifier.height(24.dp))
        BigButton("설정 파일 가져오기", p.primary, p.onPrimary, Modifier.fillMaxWidth().height(56.dp), onClick = import)
        error?.let {
            Spacer(Modifier.height(16.dp))
            Banner(it, p.errorBg, p.errorText)
        }
        Spacer(Modifier.height(16.dp))
        Text("가져온 뒤에는 다운로드 폴더의 설정 파일을 지워 주세요.", fontSize = 13.sp, color = p.muted)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HomeScreen(cfg: SunshineConfig, pendingAction: String?, consumeAction: () -> Unit, openSettings: () -> Unit) {
    val p = LocalPalette.current
    val ctx = LocalContext.current
    val scope = rememberCoroutineScope()
    val lifecycle = LocalLifecycleOwner.current.lifecycle

    var status by remember { mutableStateOf<PcStatus?>(null) }
    var error by remember { mutableStateOf<String?>(null) }         // last status check
    var commandError by remember { mutableStateOf<String?>(null) }  // last command; a good status check must not hide it
    var busy by remember { mutableStateOf(false) }
    var confirm by remember { mutableStateOf<Confirm?>(null) }
    var showSchedule by remember { mutableStateOf(false) }
    var tick by remember { mutableStateOf(0) }

    suspend fun refresh() {
        Repo.refresh().onSuccess { status = it; error = null }.onFailure { error = it.message }
    }

    fun run(cmd: Command, done: String) {
        scope.launch {
            busy = true
            commandError = null
            val err = try { Repo.run(cmd) } finally { busy = false }
            if (err != null) commandError = err else Toast.makeText(ctx, done, Toast.LENGTH_SHORT).show()
            refresh()
        }
    }

    // Poll while the screen is visible; faster while the PC is changing state.
    LaunchedEffect(cfg) {
        lifecycle.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            while (true) {
                refresh()
                val s = status?.state
                delay(if (s == PcState.WAKING || s == PcState.STOPPING) 2000 else 5000)
            }
        }
    }
    // Keep "방금 / n초 전" and the countdown moving between polls.
    LaunchedEffect(Unit) { while (true) { delay(1000); tick++ } }

    // Shortcut / tile / widget requests.
    LaunchedEffect(pendingAction) {
        when (pendingAction) {
            ACTION_WAKE -> run(Command.Wake, "켜기 신호를 보냈어요.")
            ACTION_SHUTDOWN -> confirm = Confirm.Shutdown
            ACTION_RESTART -> confirm = Confirm.Restart
            ACTION_SCHEDULE_30 -> run(Command.Schedule(30), "30분 뒤에 꺼져요.")
            ACTION_CANCEL -> run(Command.CancelSchedule, "예약을 취소했어요.")
        }
        if (pendingAction != null) consumeAction()
    }

    val s = status
    Column(
        Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()
            .verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 16.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("내 PC", fontSize = 26.sp, fontWeight = FontWeight.ExtraBold, color = p.text, modifier = Modifier.weight(1f))
            IconButton(
                onClick = openSettings,
                modifier = Modifier.size(44.dp).semantics { contentDescription = "설정" },
                colors = IconButtonDefaults.iconButtonColors(containerColor = p.card, contentColor = p.muted),
                shape = RoundedCornerShape(12.dp),
            ) { Icon(painterResource(R.drawable.ic_tune), contentDescription = null, modifier = Modifier.size(20.dp)) }
        }

        StatusCard(cfg, s, tick)

        s?.schedule?.let { sch ->
            val remain = remember(tick, sch) { Duration.between(Instant.now(), sch.at).seconds }
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(p.warnBg).padding(start = 16.dp, end = 12.dp, top = 12.dp, bottom = 12.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(painterResource(R.drawable.ic_timer), null, tint = p.warnSub, modifier = Modifier.size(22.dp))
                Spacer(Modifier.width(12.dp))
                Column(Modifier.weight(1f)) {
                    val verb = if (sch.action == "restart") "재시작돼요" else "꺼져요"
                    Text("${timeFmt.format(sch.at)}에 $verb", fontSize = 14.sp, fontWeight = FontWeight.Bold, color = p.warnText)
                    Text("${fmtDuration(remain + 59)} 남음", fontSize = 12.sp, color = p.warnSub)
                }
                BigButton("예약 취소", p.card, p.warnSub, Modifier.height(40.dp), enabled = !busy, small = true) {
                    run(Command.CancelSchedule, "예약을 취소했어요.")
                }
            }
        }

        commandError?.let { Banner("명령을 보내지 못했어요. $it", p.errorBg, p.errorText) { commandError = null } }
        error?.let { Banner(it, p.errorBg, p.errorText) }
        s?.warning?.let { Banner(it, p.warnBg, p.warnText) }
        certWarning(cfg)?.let { Banner(it, p.warnBg, p.warnText) }

        when (s?.state) {
            PcState.ON -> Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Tile("끄기", R.drawable.ic_power, p.danger, p.onDanger, !busy, Modifier.weight(1f)) { confirm = Confirm.Shutdown }
                    Tile("재시작", R.drawable.ic_restart, p.card, p.text, !busy, Modifier.weight(1f)) { confirm = Confirm.Restart }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Tile("절전", R.drawable.ic_sleep, p.card, p.text, !busy, Modifier.weight(1f)) { confirm = Confirm.Sleep }
                    Tile("예약 끄기", R.drawable.ic_timer, p.card, p.text, !busy, Modifier.weight(1f)) { showSchedule = true }
                }
            }
            PcState.OFF -> Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                BigButton("켜기", p.primary, p.onPrimary, Modifier.fillMaxWidth().height(72.dp), enabled = !busy, icon = R.drawable.ic_power) {
                    run(Command.Wake, "켜기 신호를 보냈어요.")
                }
                Text("켜는 데 보통 30초~1분 걸려요.", fontSize = 13.sp, color = p.muted, modifier = Modifier.padding(start = 4.dp))
            }
            PcState.WAKING, PcState.STOPPING -> Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(p.card).padding(20.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircularProgressIndicator(Modifier.size(28.dp), color = p.text, strokeWidth = 3.dp)
                Spacer(Modifier.width(16.dp))
                Column {
                    Text(if (s.state == PcState.WAKING) "켜는 중이에요" else "끄는 중이에요", fontSize = 16.sp, fontWeight = FontWeight.Bold, color = p.text)
                    Text(if (s.state == PcState.WAKING) "3분이 지나도 안 켜지면 BIOS의 Wake on LAN 설정을 확인해 주세요." else "잠시 뒤 꺼짐으로 바뀌어요.",
                        fontSize = 13.sp, color = p.muted)
                }
            }
            null -> if (error == null) Box(Modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
                CircularProgressIndicator(color = p.muted)
            }
        }

        Text(
            "${cfg.host} · 인증서 ${DateTimeFormatter.ofPattern("yyyy.MM.dd").withZone(ZoneId.systemDefault()).format(cfg.certificate.notAfter.toInstant())}까지",
            fontSize = 12.sp, color = p.muted, modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
    }

    confirm?.let { c ->
        AlertDialog(
            onDismissRequest = { confirm = null },
            title = { Text(c.title) },
            text = { Text(c.body) },
            confirmButton = {
                TextButton(onClick = {
                    confirm = null
                    run(c.cmd, "${c.button} 명령을 보냈어요.")
                }) { Text(c.button, color = if (c == Confirm.Sleep) p.text else p.danger, fontWeight = FontWeight.Bold) }
            },
            dismissButton = { TextButton(onClick = { confirm = null }) { Text("그만두기", color = p.muted) } },
            containerColor = p.card,
        )
    }

    if (showSchedule) {
        ScheduleSheet(
            onDismiss = { showSchedule = false },
            onPick = { minutes, action ->
                showSchedule = false
                val verb = if (action == "restart") "재시작돼요" else "꺼져요"
                run(Command.Schedule(minutes, action), "${fmtDuration(minutes * 60L)} 뒤에 $verb.")
            },
        )
    }
}

@Composable
private fun StatusCard(cfg: SunshineConfig, s: PcStatus?, tick: Int) {
    val p = LocalPalette.current
    val (label, color, iconBg) = when (s?.state) {
        PcState.ON -> Triple("켜져 있어요", p.ok, p.okBg)
        PcState.OFF -> Triple("꺼져 있어요", p.muted, p.offBg)
        PcState.WAKING -> Triple("켜는 중", p.warnSub, p.warnBg)
        PcState.STOPPING -> Triple("끄는 중", p.warnSub, p.warnBg)
        null -> Triple("확인하는 중", p.muted, p.offBg)
    }
    Column(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(p.card).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.size(52.dp).clip(RoundedCornerShape(14.dp)).background(iconBg), contentAlignment = Alignment.Center) {
                Icon(painterResource(R.drawable.ic_monitor), null, tint = color, modifier = Modifier.size(26.dp))
            }
            Spacer(Modifier.width(14.dp))
            Column {
                Text(s?.hostname ?: cfg.pcName, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = p.text)
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.size(8.dp).clip(CircleShape).background(color))
                    Spacer(Modifier.width(6.dp))
                    Text(label, fontSize = 14.sp, fontWeight = FontWeight.SemiBold, color = color)
                }
            }
        }
        Box(Modifier.fillMaxWidth().height(1.dp).background(p.line))
        Row(Modifier.fillMaxWidth()) {
            Stat("켜진 시간", s?.uptimeSeconds?.takeIf { s.state == PcState.ON || s.state == PcState.STOPPING }?.let { fmtDuration(it) } ?: "-", Modifier.weight(1f))
            Stat("연결", s?.route ?: "-", Modifier.weight(1f))
            Stat("확인", remember(tick, s) { fmtAgo(s?.checkedAt) }, Modifier.weight(1f))
        }
    }
}

@Composable
private fun Stat(label: String, value: String, modifier: Modifier) {
    val p = LocalPalette.current
    Column(modifier) {
        Text(label, fontSize = 12.sp, color = p.muted)
        Text(value, fontSize = 15.sp, fontWeight = FontWeight.Bold, color = p.text, maxLines = 1)
    }
}

@Composable
private fun Tile(label: String, icon: Int, bg: Color, fg: Color, enabled: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        enabled = enabled,
        shape = RoundedCornerShape(20.dp),
        color = bg,
        contentColor = fg,
        modifier = modifier.height(112.dp),
    ) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.SpaceBetween) {
            Icon(painterResource(icon), null, modifier = Modifier.size(26.dp))
            Text(label, fontSize = 17.sp, fontWeight = FontWeight.Bold)
        }
    }
}

@Composable
private fun BigButton(
    text: String, bg: Color, fg: Color, modifier: Modifier, enabled: Boolean = true,
    icon: Int? = null, small: Boolean = false, onClick: () -> Unit,
) {
    Surface(onClick = onClick, enabled = enabled, shape = RoundedCornerShape(if (small) 10.dp else 20.dp), color = bg, contentColor = fg, modifier = modifier) {
        Row(Modifier.padding(horizontal = 14.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
            icon?.let {
                Icon(painterResource(it), null, modifier = Modifier.size(24.dp))
                Spacer(Modifier.width(10.dp))
            }
            Text(text, fontSize = if (small) 14.sp else 19.sp, fontWeight = FontWeight.Bold)
        }
    }
}

@Composable
private fun Banner(text: String, bg: Color, fg: Color, onClose: (() -> Unit)? = null) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(bg).padding(14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(painterResource(R.drawable.ic_alert), null, tint = fg, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(10.dp))
        Text(text, fontSize = 14.sp, color = fg, modifier = Modifier.weight(1f))
        onClose?.let {
            IconButton(onClick = it, modifier = Modifier.size(32.dp).semantics { contentDescription = "닫기" }) {
                Icon(painterResource(R.drawable.ic_cancel), null, tint = fg, modifier = Modifier.size(18.dp))
            }
        }
    }
}

private fun certWarning(cfg: SunshineConfig): String? {
    val days = Duration.between(Instant.now(), cfg.certificate.notAfter.toInstant()).toDays()
    return when {
        cfg.certificate.notAfter.toInstant().isBefore(Instant.now()) -> "인증서가 만료됐어요. 새 설정 파일을 만들어 설정에서 다시 가져와 주세요."
        days < 30 -> "인증서가 ${days}일 뒤 만료돼요. 새 설정 파일을 준비해 주세요."
        else -> null
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ScheduleSheet(onDismiss: () -> Unit, onPick: (Int, String) -> Unit) {
    val p = LocalPalette.current
    val sheet = rememberModalBottomSheetState(skipPartiallyExpanded = true)
    var minutes by remember { mutableStateOf(30) }
    var custom by remember { mutableStateOf("") }
    var action by remember { mutableStateOf("shutdown") }
    val choices = listOf(15 to "15분", 30 to "30분", 60 to "1시간", 120 to "2시간")
    // null = what was typed is out of range
    val picked = if (custom.isEmpty()) minutes else custom.toIntOrNull()?.takeIf { it in 1..1440 }

    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheet, containerColor = p.card) {
        Column(Modifier.padding(horizontal = 20.dp).padding(bottom = 24.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
            Text("예약", fontSize = 20.sp, fontWeight = FontWeight.ExtraBold, color = p.text)
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                listOf("shutdown" to "끄기", "restart" to "재시작").forEachIndexed { i, (v, l) ->
                    SegmentedButton(
                        selected = action == v, onClick = { action = v },
                        shape = SegmentedButtonDefaults.itemShape(i, 2),
                    ) { Text(l) }
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                choices.forEach { (m, l) ->
                    FilterChip(
                        selected = custom.isEmpty() && minutes == m,
                        onClick = { minutes = m; custom = "" },
                        label = { Text(l, fontSize = 14.sp) },
                        modifier = Modifier.height(40.dp),
                        colors = FilterChipDefaults.filterChipColors(selectedContainerColor = p.primary, selectedLabelColor = p.onPrimary),
                    )
                }
            }
            OutlinedTextField(
                value = custom,
                onValueChange = { v -> custom = v.filter { it.isDigit() }.take(4) },
                label = { Text("직접 (분, 1~1440)") },
                singleLine = true,
                isError = picked == null,
                supportingText = if (picked == null) ({ Text("1~1440 사이로 적어 주세요.") }) else null,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth(),
            )
            val verb = if (action == "restart") "재시작" else "끄기"
            val label = picked?.let { "${fmtDuration(it * 60L)} 뒤 (${timeFmt.format(Instant.now().plusSeconds(it * 60L))}) $verb" }
            BigButton(
                label ?: "시간을 확인해 주세요",
                if (picked != null) p.primary else p.line, if (picked != null) p.onPrimary else p.muted,
                Modifier.fillMaxWidth().height(56.dp), enabled = picked != null,
            ) { picked?.let { onPick(it, action) } }
            Text("PC 화면에도 윈도우가 미리 알려 줘요.", fontSize = 13.sp, color = p.muted)
        }
    }
}

@Composable
private fun SettingsScreen(cfg: SunshineConfig, close: () -> Unit) {
    val p = LocalPalette.current
    var error by remember { mutableStateOf<String?>(null) }
    var ask by remember { mutableStateOf(false) }
    val import = rememberImporter { err -> error = err; if (err == null) close() }
    val dateFmt = DateTimeFormatter.ofPattern("yyyy.MM.dd").withZone(ZoneId.systemDefault())

    Column(
        Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = close, modifier = Modifier.semantics { contentDescription = "뒤로" }) {
                Icon(painterResource(R.drawable.ic_back), null, tint = p.text)
            }
            Text("설정", fontSize = 22.sp, fontWeight = FontWeight.ExtraBold, color = p.text)
        }
        Column(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(20.dp)).background(p.card).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Info("PC 이름", cfg.pcName)
            Info("서버 주소", cfg.host)
            Info("집 와이파이에서", cfg.lan ?: "-")
            Info("WireGuard에서", cfg.vpn ?: "-")
            Info("인증서", cfg.certificate.subjectX500Principal.name.removePrefix("CN="))
            Info("인증서 만료", dateFmt.format(cfg.certificate.notAfter.toInstant()))
            Info("토큰", "••••" + cfg.token.takeLast(4))
        }
        error?.let { Banner(it, p.errorBg, p.errorText) }
        BigButton("설정 파일 다시 가져오기", p.primary, p.onPrimary, Modifier.fillMaxWidth().height(52.dp), onClick = import)
        Box(
            Modifier.fillMaxWidth().height(52.dp).clip(RoundedCornerShape(20.dp)).border(1.dp, p.danger, RoundedCornerShape(20.dp)),
        ) {
            BigButton("이 폰에서 설정 지우기", Color.Transparent, p.danger, Modifier.fillMaxSize()) { ask = true }
        }
        Text("빠른 설정 타일: 알림창을 내려 연필(편집)에서 'PC 전원'을 끌어다 놓아요.\n위젯: 홈 화면을 길게 눌러 위젯에서 Sunshine을 골라요.",
            fontSize = 13.sp, color = p.muted, lineHeight = 20.sp)
    }

    if (ask) {
        AlertDialog(
            onDismissRequest = { ask = false },
            title = { Text("설정을 지울까요?") },
            text = { Text("인증서와 토큰이 이 폰에서 지워져요. 다시 쓰려면 설정 파일을 또 가져와야 해요.") },
            confirmButton = { TextButton(onClick = { ask = false; Repo.setConfig(null) }) { Text("지우기", color = p.danger, fontWeight = FontWeight.Bold) } },
            dismissButton = { TextButton(onClick = { ask = false }) { Text("그만두기", color = p.muted) } },
            containerColor = p.card,
        )
    }
}

@Composable
private fun Info(label: String, value: String) {
    val p = LocalPalette.current
    Row {
        Text(label, fontSize = 14.sp, color = p.muted, modifier = Modifier.width(120.dp))
        Text(value, fontSize = 14.sp, color = p.text, fontWeight = FontWeight.SemiBold)
    }
}
