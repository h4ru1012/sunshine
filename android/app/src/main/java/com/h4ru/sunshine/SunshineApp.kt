package com.h4ru.sunshine

import android.app.Application
import android.content.Context
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant

/** Shared state for the activity, the quick settings tile and the widget. */
class SunshineApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Repo.init(this)
    }
}

/** Like runCatching, but leaving the screen mid-request is not a failure to report. */
private suspend fun <T> attempt(block: suspend () -> T): Result<T> = try {
    Result.success(block())
} catch (e: CancellationException) {
    throw e
} catch (e: Exception) {
    Result.failure(e)
}

/** What the tile and widgets show when they can't ask the server right now. */
data class CachedStatus(
    val id: String, val name: String, val type: String,
    val state: PcState?, val scheduleAt: Instant?, val scheduleAction: String?,
)

object Repo {
    private lateinit var app: Context
    private var api: SunshineApi? = null

    /** Goes up whenever the cached status may have changed; the tile redraws on it. */
    private val _changes = MutableStateFlow(0)
    val changes: StateFlow<Int> = _changes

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
        if (c == null) prefs.edit().clear().apply()
        notifySurfaces()
    }

    // ---- cache for tile / widgets ----

    private val prefs get() = app.getSharedPreferences("status", Context.MODE_PRIVATE)

    /** The devices as last seen. Never empty: before the first answer it is the PC of the setup file. */
    fun cachedAll(): List<CachedStatus> {
        val list = try {
            val a = JSONArray(prefs.getString("devices", "[]"))
            List(a.length()) { i ->
                val o = a.getJSONObject(i)
                CachedStatus(
                    id = o.getString("id"), name = o.getString("name"), type = o.getString("type"),
                    state = o.optString("state").ifEmpty { null }?.let { PcState.valueOf(it) },
                    scheduleAt = o.optLong("schedule_at").takeIf { it > 0 }?.let { Instant.ofEpochSecond(it) }?.takeIf { it.isAfter(Instant.now()) },
                    scheduleAction = o.optString("schedule_action"),
                )
            }
        } catch (e: Exception) {
            emptyList()
        }
        return list.ifEmpty { listOf(CachedStatus("", _config.value?.pcName ?: "내 PC", "pc", null, null, null)) }
    }

    /** One device; null means the default one. A device that is gone never turns into another one. */
    fun cached(id: String? = null): CachedStatus = cachedAll().let { all ->
        if (id == null) all.first { it.id == defaultId() }
        else all.firstOrNull { it.id == id } ?: CachedStatus(id, "없는 기기", "pc", null, null, null)
    }

    /** The device for the tile, the icon menu and widgets that were not given one. */
    fun defaultId(): String {
        val ids = cachedAll().map { it.id }
        return prefs.getString("default_device", null)?.takeIf { it in ids } ?: ids.first()
    }

    fun setDefault(id: String) {
        prefs.edit().putString("default_device", id).apply()
        notifySurfaces()
    }

    private fun saveCache(devices: List<CachedStatus>) {
        val a = JSONArray()
        for (d in devices) a.put(
            JSONObject().put("id", d.id).put("name", d.name).put("type", d.type).put("state", d.state?.name ?: "")
                .put("schedule_at", d.scheduleAt?.epochSecond ?: 0L).put("schedule_action", d.scheduleAction ?: "")
        )
        prefs.edit().putString("devices", a.toString()).apply()
    }

    /** Asks the server; updates the cache, widgets and tile. */
    suspend fun refresh(): Result<List<Device>> {
        val a = api ?: return Result.failure(ApiException("먼저 설정 파일을 가져와 주세요."))
        val r = attempt { a.devices() }
        r.onSuccess { l -> saveCache(l.map { CachedStatus(it.id, it.name, it.type, it.status?.state, it.status?.schedule?.at, it.status?.schedule?.action) }) }
            .onFailure { saveCache(cachedAll().map { it.copy(state = null, scheduleAt = null, scheduleAction = null) }) }
        notifySurfaces()
        return r
    }

    /** Runs one command on a device and refreshes. Returns an error message or null. */
    suspend fun run(id: String, cmd: Command): String? {
        val a = api ?: return "먼저 설정 파일을 가져와 주세요."
        val r = attempt {
            when (cmd) {
                Command.Wake -> a.wake(id)
                Command.Shutdown -> a.power(id, "shutdown")
                Command.Restart -> a.power(id, "restart")
                Command.Sleep -> a.power(id, "sleep")
                is Command.Schedule -> a.schedule(id, cmd.minutes, cmd.action)
                Command.CancelSchedule -> a.cancelSchedule(id)
            }
        }
        refresh()
        return r.exceptionOrNull()?.message
    }

    fun notifySurfaces() {
        if (!::app.isInitialized) return
        _changes.value++
        PowerWidget.updateAll(app)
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
