package com.h4ru.sunshine

import android.app.AlarmManager
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.SystemClock
import android.view.View
import android.widget.RemoteViews
import java.time.ZoneId
import java.time.format.DateTimeFormatter

/**
 * Home screen widget: state and a button (켜기, or 종료 which asks in the app).
 * One provider class per size, because the widget picker lists providers. This one is 4x1;
 * its class name must stay, or widgets already on the home screen disappear.
 */
open class PowerWidget : AppWidgetProvider() {
    protected open val layout = R.layout.widget_power

    override fun onUpdate(ctx: Context, mgr: AppWidgetManager, ids: IntArray) {
        mgr.updateAppWidget(ids, views(ctx, layout))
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
        private val sizes = listOf(
            PowerWidget::class.java to R.layout.widget_power,
            PowerWidget1x1::class.java to R.layout.widget_power_1x1,
            PowerWidget2x1::class.java to R.layout.widget_power_2x1,
            PowerWidget2x2::class.java to R.layout.widget_power_2x2,
            PowerWidget4x2::class.java to R.layout.widget_power_4x2,
        )
        private val timeFmt = DateTimeFormatter.ofPattern("HH:mm").withZone(ZoneId.systemDefault())

        fun updateAll(ctx: Context) {
            val mgr = AppWidgetManager.getInstance(ctx)
            var any = false
            for ((cls, layout) in sizes) {
                val ids = mgr.getAppWidgetIds(ComponentName(ctx, cls))
                if (ids.isEmpty()) continue
                mgr.updateAppWidget(ids, views(ctx, layout))
                any = true
            }
            if (any) followUp(ctx)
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

        /** Colour from resources; on Android 12+ the launcher resolves it, so it follows dark mode by itself. */
        private fun RemoteViews.color(ctx: Context, id: Int, method: String, res: Int) {
            if (Build.VERSION.SDK_INT >= 31) setColor(id, method, res) else setInt(id, method, ctx.getColor(res))
        }

        private fun views(ctx: Context, layout: Int): RemoteViews {
            val c = Repo.cached()
            val configured = Repo.config.value != null
            val v = RemoteViews(ctx.packageName, layout)
            val small = layout == R.layout.widget_power_1x1
            val wide = layout == R.layout.widget_power || layout == R.layout.widget_power_4x2
            val off = c.scheduleAt?.let { timeFmt.format(it) }

            val verb = if (c.scheduleAction == "restart") "재시작" else "종료"

            val (text, dot) = when {
                !configured -> "설정 필요" to R.drawable.dot_off
                c.state == PcState.ON -> when {
                    off == null -> "켜짐"
                    wide -> "켜짐 · $off $verb 예정"
                    small -> "~$off"
                    else -> "$off $verb"
                } to R.drawable.dot_on
                c.state == PcState.WAKING -> "켜는 중…" to R.drawable.dot_warn
                c.state == PcState.STOPPING -> "종료 중…" to R.drawable.dot_warn
                c.state == PcState.OFF -> "꺼짐" to R.drawable.dot_off
                else -> (if (wide) "연결 안 됨 · 눌러서 다시 확인" else "연결 안 됨") to R.drawable.dot_off
            }
            v.setTextViewText(R.id.widget_status, text)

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

            val open = if (configured && c.state == null) broadcast(ACTION_WIDGET_REFRESH, 10) else activity(null, 11)
            val on = configured && c.state == PcState.ON
            // What the main button does now; null while there is nothing to press.
            val press = when {
                !configured -> null
                on -> activity(ACTION_SHUTDOWN, 12)
                c.state == PcState.OFF -> broadcast(ACTION_WIDGET_WAKE, 13)
                else -> null
            }

            if (small) {
                v.setInt(R.id.widget_icon, "setBackgroundResource", dot)
                v.setOnClickPendingIntent(R.id.widget_root, press ?: open)
                val hint = when { press == null -> ""; on -> ", 눌러서 종료"; else -> ", 눌러서 켜기" }
                v.setContentDescription(R.id.widget_root, "${c.name} $text$hint")
                return v
            }

            v.setTextViewText(R.id.widget_name, c.name)
            v.setImageViewResource(R.id.widget_dot, dot)
            v.setOnClickPendingIntent(R.id.widget_root, open)

            val icon = layout == R.layout.widget_power_2x1
            val button = if (icon) R.id.widget_icon else R.id.widget_button
            v.setViewVisibility(button, if (press != null) View.VISIBLE else View.GONE)
            if (press != null) {
                val label = if (on) "종료" else "켜기"
                if (icon) v.setContentDescription(button, label) else v.setTextViewText(button, label)
                v.setInt(button, "setBackgroundResource", if (on) R.drawable.widget_btn_danger else R.drawable.widget_btn_primary)
                v.color(ctx, button, if (icon) "setColorFilter" else "setTextColor", if (on) R.color.w_on_danger else R.color.w_on_primary)
                v.setOnClickPendingIntent(button, press)
            }

            if (layout == R.layout.widget_power_4x2) {
                v.setViewVisibility(R.id.widget_buttons, if (press != null) View.VISIBLE else View.GONE)
                val vis = if (on) View.VISIBLE else View.GONE
                v.setViewVisibility(R.id.widget_restart, vis)
                v.setViewVisibility(R.id.widget_schedule, vis)
                if (on) {
                    v.setOnClickPendingIntent(R.id.widget_restart, activity(ACTION_RESTART, 15))
                    v.setTextViewText(R.id.widget_schedule, if (off != null) "예약 취소" else "30분 뒤 종료")
                    v.setOnClickPendingIntent(R.id.widget_schedule, if (off != null) activity(ACTION_CANCEL, 16) else activity(ACTION_SCHEDULE_30, 17))
                }
            }
            return v
        }
    }
}

class PowerWidget1x1 : PowerWidget() { override val layout = R.layout.widget_power_1x1 }
class PowerWidget2x1 : PowerWidget() { override val layout = R.layout.widget_power_2x1 }
class PowerWidget2x2 : PowerWidget() { override val layout = R.layout.widget_power_2x2 }
class PowerWidget4x2 : PowerWidget() { override val layout = R.layout.widget_power_4x2 }
