package com.h4ru.sunshine

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch

/** Quick settings tile: shows the PC state; tap = turn on, or (when on) ask before turning off. */
class PowerTileService : TileService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var watching: Job? = null

    override fun onStartListening() {
        super.onStartListening()
        listening = true
        watching?.cancel()
        watching = scope.launch { Repo.changes.collect { render() } }
        if (Repo.config.value != null) RelayJob.refresh(this)
    }

    override fun onStopListening() {
        listening = false
        watching?.cancel()
        super.onStopListening()
    }

    override fun onClick() {
        super.onClick()
        if (Repo.config.value == null) {
            openApp(null)
            return
        }
        when (Repo.cached().state) {
            PcState.ON -> openApp(ACTION_SHUTDOWN)
            PcState.WAKING, PcState.STOPPING -> openApp(null)
            else -> {
                qsTile?.apply { state = Tile.STATE_ACTIVE; setSub("켜는 중…"); updateTile() }
                RelayJob.wake(this, Repo.defaultId())
            }
        }
    }

    @SuppressLint("StartActivityAndCollapseDeprecated")
    private fun openApp(action: String?) {
        val i = (if (action != null) commandIntent(this, action, Repo.defaultId()) else Intent(this, MainActivity::class.java).setAction(Intent.ACTION_MAIN)).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        if (Build.VERSION.SDK_INT >= 34) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 1, i, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(i)
        }
    }

    private fun Tile.setSub(text: String) {
        if (Build.VERSION.SDK_INT >= 29) subtitle = text
    }

    private fun render() {
        val t = qsTile ?: return
        val c = Repo.cached()
        t.icon = Icon.createWithResource(this, R.drawable.ic_power)
        t.label = if (Repo.config.value == null) "PC 전원" else c.name
        when {
            Repo.config.value == null -> { t.state = Tile.STATE_INACTIVE; t.setSub("설정 필요") }
            c.state == PcState.ON -> { t.state = Tile.STATE_ACTIVE; t.setSub(if (c.scheduleAt != null) "켜짐 · 예약 있음" else "켜짐") }
            c.state == PcState.WAKING -> { t.state = Tile.STATE_ACTIVE; t.setSub("켜는 중…") }
            c.state == PcState.STOPPING -> { t.state = Tile.STATE_INACTIVE; t.setSub("종료 중…") }
            c.state == PcState.OFF -> { t.state = Tile.STATE_INACTIVE; t.setSub("꺼짐 · 눌러서 켜기") }
            else -> { t.state = Tile.STATE_INACTIVE; t.setSub("연결 안 됨") }
        }
        t.updateTile()
    }

    override fun onDestroy() {
        listening = false
        scope.cancel()
        super.onDestroy()
    }

    companion object {
        /** True while the quick settings panel shows the tile. */
        @Volatile
        var listening = false
            private set
    }
}
