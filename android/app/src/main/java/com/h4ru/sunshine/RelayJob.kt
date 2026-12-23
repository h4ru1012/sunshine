package com.h4ru.sunshine

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.os.Build
import android.os.PersistableBundle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Network work for the tile and the widget. Recent Android versions block the network of an app
 * that has no screen open, except inside a job that asks for it.
 */
class RelayJob : JobService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private val running = mutableMapOf<Int, Job>()

    override fun onStartJob(params: JobParameters): Boolean {
        running[params.jobId] = scope.launch {
            // A tap that could not be sent in time (no network) must not turn the PC on hours later.
            val age = System.currentTimeMillis() - params.extras.getLong(ASKED_AT)
            val wake = params.extras.getString(WAKE)
            if (wake != null && age in 0..WAKE_MAX_AGE_MS) Repo.run(wake, Command.Wake) else Repo.refresh()
            // Follow along while the tile is on screen and the PC is changing state.
            while (PowerTileService.listening && Repo.cached().state.let { it == PcState.WAKING || it == PcState.STOPPING }) {
                delay(3000)
                Repo.refresh()
            }
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters): Boolean {
        running.remove(params.jobId)?.cancel()
        return false
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    companion object {
        private const val ID_REFRESH = 1
        private const val ID_WAKE = 0x10000 // plus 16 bits per device, so waking one does not replace another
        private const val WAKE = "wake"
        private const val ASKED_AT = "asked_at"
        private const val WAKE_MAX_AGE_MS = 60_000L

        fun refresh(ctx: Context) = start(ctx, ID_REFRESH, null)
        fun wake(ctx: Context, device: String) = start(ctx, ID_WAKE + (device.hashCode() and 0xffff), device)

        private fun start(ctx: Context, id: Int, wake: String?) {
            val js = ctx.getSystemService(JobScheduler::class.java)
            fun job(fast: Boolean) = JobInfo.Builder(id, ComponentName(ctx, RelayJob::class.java))
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setExtras(PersistableBundle().apply { putLong(ASKED_AT, System.currentTimeMillis()); putString(WAKE, wake) })
                .apply { if (fast && Build.VERSION.SDK_INT >= 31) setExpedited(true) }
                .build()
            // Expedited jobs start at once but have a daily quota.
            if (js.schedule(job(fast = true)) != JobScheduler.RESULT_SUCCESS) js.schedule(job(fast = false))
        }
    }
}
