package com.h4ru.sunshine

import android.app.Application
import android.content.ComponentName
import android.content.Context
import android.service.quicksettings.TileService
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import java.time.Instant

/** Shared state for the activity, the quick settings tile and the widget. */
class SunshineApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Repo.init(this)
    }
}

/** What the tile and widget show when they can't ask the server right now. */
data class CachedStatus(val state: PcState?, val name: String, val scheduleAt: Instant?, val error: String?)

object Repo {
    private lateinit var app: Context
    private var api: SunshineApi? = null

    private val _config = MutableStateFlow<SunshineConfig?>(null)
    val config: StateFlow<SunshineConfig?> = _config

    fun init(ctx: Context) {
        app = ctx.applicationContext
        setConfig(SunshineConfig.load(app), persist = false)
    }

    fun setConfig(c: SunshineConfig?, persist: Boolean = true) {
        if (persist) {
            if (c == null) SunshineConfig.clear(app) else SunshineConfig.save(app, c)
        }
        _config.value = c
        api = c?.let { SunshineApi(app, it) }
        if (c == null) saveCache(null, null, null)
        notifySurfaces()
    }

    fun api(): SunshineApi? = api

    // ---- cache for tile / widget ----

    private val prefs get() = app.getSharedPreferences("status", Context.MODE_PRIVATE)

    fun cached(): CachedStatus {
        val p = prefs
        val state = p.getString("state", null)?.let { runCatching { PcState.valueOf(it) }.getOrNull() }
        val at = p.getLong("schedule_at", 0L).takeIf { it > 0 }?.let { Instant.ofEpochSecond(it) }
            ?.takeIf { it.isAfter(Instant.now()) }
        return CachedStatus(state, _config.value?.pcName ?: p.getString("name", null) ?: "내 PC", at, p.getString("error", null))
    }

    private fun saveCache(state: PcState?, scheduleAt: Instant?, error: String?) {
        prefs.edit()
            .putString("state", state?.name)
            .putLong("schedule_at", scheduleAt?.epochSecond ?: 0L)
            .putString("error", error)
            .putString("name", _config.value?.pcName)
            .apply()
    }

    /** Asks the server; updates the cache, widget and tile. */
    suspend fun refresh(): Result<PcStatus> {
        val a = api ?: return Result.failure(ApiException("먼저 설정 파일을 가져와 주세요."))
        val r = runCatching { a.status() }
        r.onSuccess { saveCache(it.state, it.schedule?.at, null) }
            .onFailure { saveCache(null, null, it.message) }
        notifySurfaces()
        return r
    }

    /** Runs one command and refreshes. Returns an error message or null. */
    suspend fun run(cmd: Command): String? {
        val a = api ?: return "먼저 설정 파일을 가져와 주세요."
        val r = runCatching {
            when (cmd) {
                Command.Wake -> a.wake()
                Command.Shutdown -> a.power("shutdown")
                Command.Restart -> a.power("restart")
                Command.Sleep -> a.power("sleep")
                is Command.Schedule -> a.schedule(cmd.minutes, cmd.action)
                Command.CancelSchedule -> a.cancelSchedule()
            }
        }
        refresh()
        return r.exceptionOrNull()?.message
    }

    fun notifySurfaces() {
        if (!::app.isInitialized) return
        PowerWidget.updateAll(app)
        runCatching { TileService.requestListeningState(app, ComponentName(app, PowerTileService::class.java)) }
    }
}

sealed interface Command {
    data object Wake : Command
    data object Shutdown : Command
    data object Restart : Command
    data object Sleep : Command
    data class Schedule(val minutes: Int, val action: String = "shutdown") : Command
    data object CancelSchedule : Command
}
