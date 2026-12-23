package com.h4ru.sunshine

import android.app.AlarmManager
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import android.view.View
import android.widget.RemoteViews
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/** Home screen widget: PC name, state, and one button (켜기, or 끄기 which asks in the app). */
class PowerWidget : AppWidgetProvider() {

    override fun onUpdate(ctx: Context, mgr: AppWidgetManager, ids: IntArray) {
        render(ctx, mgr, ids)
        if (Repo.config.value != null) RelayJob.refresh(ctx)
    }

    override fun onReceive(ctx: Context, intent: Intent) {
        when (intent.action) {
            ACTION_WIDGET_WAKE -> RelayJob.wake(ctx)
            ACTION_WIDGET_REFRESH -> if (Repo.config.value != null) RelayJob.refresh(ctx)
            else -> super.onReceive(ctx, intent)
        }
    }

    companion object {
        private const val ACTION_WIDGET_WAKE = "com.h4ru.sunshine.WIDGET_WAKE"
        private const val ACTION_WIDGET_REFRESH = "com.h4ru.sunshine.WIDGET_REFRESH"
        private val timeFmt = DateTimeFormatter.ofPattern("HH:mm").withZone(ZoneId.systemDefault())

        fun updateAll(ctx: Context) {
            val mgr = AppWidgetManager.getInstance(ctx)
            val ids = mgr.getAppWidgetIds(ComponentName(ctx, PowerWidget::class.java))
            if (ids.isEmpty()) return
            render(ctx, mgr, ids)
            followUp(ctx)
        }

        /** While the PC is turning on or off, check again soon; the regular update is only every 30 minutes. */
        private fun followUp(ctx: Context) {
            val pi = PendingIntent.getBroadcast(
                ctx, 14, Intent(ctx, PowerWidget::class.java).setAction(ACTION_WIDGET_REFRESH),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
            )
            val am = ctx.getSystemService(AlarmManager::class.java)
            when (Repo.cached().state) {
                PcState.WAKING, PcState.STOPPING ->
                    am.set(AlarmManager.ELAPSED_REALTIME, SystemClock.elapsedRealtime() + 20_000, pi)
                else -> am.cancel(pi)
            }
        }

        private fun render(ctx: Context, mgr: AppWidgetManager, ids: IntArray) {
            val c = Repo.cached()
            val configured = Repo.config.value != null
            val v = RemoteViews(ctx.packageName, R.layout.widget_power)
            v.setTextViewText(R.id.widget_name, c.name)

            val (text, dot) = when {
                !configured -> "설정이 필요해요" to R.drawable.dot_off
                c.state == PcState.ON -> (if (c.scheduleAt != null) "켜짐 · ${timeFmt.format(c.scheduleAt)}에 꺼져요" else "켜짐") to R.drawable.dot_on
                c.state == PcState.WAKING -> "켜는 중…" to R.drawable.dot_warn
                c.state == PcState.STOPPING -> "끄는 중…" to R.drawable.dot_warn
                c.state == PcState.OFF -> "꺼짐" to R.drawable.dot_off
                else -> "연결 안 됨 · 눌러서 다시 확인" to R.drawable.dot_off
            }
            v.setTextViewText(R.id.widget_status, text)
            v.setImageViewResource(R.id.widget_dot, dot)

            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
            fun activity(action: String?, code: Int) = PendingIntent.getActivity(
                ctx, code,
                (if (action != null) commandIntent(ctx, action) else Intent(ctx, MainActivity::class.java).setAction(Intent.ACTION_MAIN)).apply {
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
                }, flags,
            )
            fun broadcast(action: String, code: Int) = PendingIntent.getBroadcast(
                ctx, code, Intent(ctx, PowerWidget::class.java).setAction(action), flags,
            )

            v.setOnClickPendingIntent(R.id.widget_root, if (configured && c.state == null) broadcast(ACTION_WIDGET_REFRESH, 10) else activity(null, 11))
            when {
                !configured || c.state == PcState.WAKING || c.state == PcState.STOPPING || c.state == null ->
                    v.setViewVisibility(R.id.widget_button, View.GONE)
                c.state == PcState.ON -> {
                    v.setViewVisibility(R.id.widget_button, View.VISIBLE)
                    v.setTextViewText(R.id.widget_button, "끄기")
                    v.setInt(R.id.widget_button, "setBackgroundResource", R.drawable.widget_btn_danger)
                    v.setTextColor(R.id.widget_button, 0xFFFFFFFF.toInt())
                    v.setOnClickPendingIntent(R.id.widget_button, activity(ACTION_SHUTDOWN, 12))
                }
                else -> {
                    v.setViewVisibility(R.id.widget_button, View.VISIBLE)
                    v.setTextViewText(R.id.widget_button, "켜기")
                    v.setInt(R.id.widget_button, "setBackgroundResource", R.drawable.widget_btn_primary)
                    v.setTextColor(R.id.widget_button, ctx.getColor(R.color.w_on_primary))
                    v.setOnClickPendingIntent(R.id.widget_button, broadcast(ACTION_WIDGET_WAKE, 13))
                }
            }
            mgr.updateAppWidget(ids, v)
        }
    }
}
