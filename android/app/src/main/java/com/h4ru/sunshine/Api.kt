package com.h4ru.sunshine

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Dns
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.IOException
import java.net.InetAddress
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.security.KeyFactory
import java.security.KeyStore
import java.security.spec.PKCS8EncodedKeySpec
import java.time.Instant
import java.util.concurrent.TimeUnit
import javax.net.ssl.KeyManagerFactory
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLException
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

enum class PcState { ON, OFF, WAKING, STOPPING }

data class Schedule(val action: String, val at: Instant, val remainingSeconds: Long)

data class PcStatus(
    val state: PcState,
    val hostname: String?,
    val uptimeSeconds: Long?,
    val schedule: Schedule?,
    val checkedAt: Instant,
    val route: String,          // "와이파이" / "VPN" / "모바일 데이터"
    val warning: String?,       // the PC is on but something needs fixing
)

class ApiException(message: String) : Exception(message)

/** Talks to sunshine-relay through nginx with the client certificate and token. */
class SunshineApi(private val ctx: Context, private val cfg: SunshineConfig) {

    private companion object {
        const val AGENT_AUTH = "PC는 켜져 있지만 에이전트가 요청을 거절했어요. 에이전트 토큰을 확인해 주세요."
    }

    private enum class Net { WIFI, VPN, OTHER }

    private fun currentNet(): Net {
        val cm = ctx.getSystemService(ConnectivityManager::class.java)
        val caps = cm.getNetworkCapabilities(cm.activeNetwork) ?: return Net.OTHER
        return when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) -> Net.VPN
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> Net.WIFI
            else -> Net.OTHER
        }
    }

    /**
     * The router does not loop the public IP back into the LAN, so at home the domain must
     * point at the Pi's LAN address. TLS still checks the certificate against cfg.host.
     */
    private val dns = object : Dns {
        override fun lookup(hostname: String): List<InetAddress> {
            if (!hostname.equals(cfg.host, ignoreCase = true)) return Dns.SYSTEM.lookup(hostname)
            val out = mutableListOf<InetAddress>()
            when (currentNet()) {
                Net.WIFI -> cfg.lan?.let { out += InetAddress.getByName(it) }
                Net.VPN -> {
                    cfg.vpn?.let { out += InetAddress.getByName(it) }
                    cfg.lan?.let { out += InetAddress.getByName(it) }
                }
                Net.OTHER -> {}
            }
            try {
                out += Dns.SYSTEM.lookup(hostname)
            } catch (e: UnknownHostException) {
                if (out.isEmpty()) throw e
            }
            return out
        }
    }

    private val client: OkHttpClient by lazy {
        val key = KeyFactory.getInstance("EC").generatePrivate(PKCS8EncodedKeySpec(cfg.keyDer))
        val ks = KeyStore.getInstance(KeyStore.getDefaultType()).apply {
            load(null, null)
            setKeyEntry("client", key, CharArray(0), arrayOf(cfg.certificate))
        }
        val kmf = KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm())
            .apply { init(ks, CharArray(0)) }
        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
            .apply { init(null as KeyStore?) }
        val tm = tmf.trustManagers.first { it is X509TrustManager } as X509TrustManager
        val ssl = SSLContext.getInstance("TLS").apply { init(kmf.keyManagers, arrayOf(tm), null) }
        OkHttpClient.Builder()
            .sslSocketFactory(ssl.socketFactory, tm)
            .dns(dns)
            .connectTimeout(3, TimeUnit.SECONDS)
            .readTimeout(10, TimeUnit.SECONDS)
            .callTimeout(15, TimeUnit.SECONDS)
            .build()
    }

    private fun routeName(): String = when (currentNet()) {
        Net.WIFI -> "와이파이"
        Net.VPN -> "VPN"
        Net.OTHER -> "모바일 데이터"
    }

    private suspend fun call(method: String, path: String, body: JSONObject? = null): JSONObject =
        withContext(Dispatchers.IO) {
            val rb = body?.toString()?.toRequestBody("application/json".toMediaType())
                ?: if (method == "GET" || method == "DELETE") null else "".toRequestBody()
            val req = Request.Builder()
                .url("https://${cfg.host}$path")
                .method(method, rb)
                .header("Authorization", "Bearer ${cfg.token}")
                .build()
            try {
                client.newCall(req).execute().use { resp ->
                    val text = resp.body?.string().orEmpty()
                    val json = try { JSONObject(text) } catch (e: Exception) { JSONObject() }
                    if (!resp.isSuccessful) {
                        throw ApiException(
                            when (resp.code) {
                                400 -> if (text.contains("SSL certificate")) "인증서를 거절당했어요." else json.optString("error", "잘못된 요청이에요.")
                                401 -> "토큰이 맞지 않아요."
                                429 -> "실패가 많아서 잠시 막혔어요. 15분 뒤에 다시 해 주세요."
                                502 -> when {
                                    json.optString("code") == "agent_auth" -> AGENT_AUTH
                                    json.has("error") -> "PC가 응답하지 않아요."
                                    else -> "라즈베리파이의 Sunshine 서비스가 멈춰 있어요."
                                }
                                else -> json.optString("error", "서버 오류 (${resp.code})")
                            }
                        )
                    }
                    json
                }
            } catch (e: ApiException) {
                throw e
            } catch (e: UnknownHostException) {
                throw ApiException("인터넷에 연결돼 있지 않아요.")
            } catch (e: SocketTimeoutException) {
                throw ApiException("집 서버가 응답하지 않아요.")
            } catch (e: SSLException) {
                throw ApiException("보안 연결에 실패했어요: ${e.message}")
            } catch (e: IOException) {
                throw ApiException("집 서버에 연결할 수 없어요.")
            }
        }

    suspend fun status(): PcStatus {
        val j = call("GET", "/api/status")
        val agent = j.optJSONObject("agent")
        val sched = agent?.optJSONObject("schedule")?.let {
            Schedule(
                action = it.optString("action", "shutdown"),
                at = Instant.parse(it.getString("at")),
                remainingSeconds = it.optLong("remaining_seconds"),
            )
        }
        return PcStatus(
            state = when (j.optString("state")) {
                "on" -> PcState.ON
                "waking" -> PcState.WAKING
                "stopping" -> PcState.STOPPING
                else -> PcState.OFF
            },
            hostname = agent?.optString("hostname")?.ifEmpty { null },
            uptimeSeconds = agent?.optLong("uptime_seconds"),
            schedule = sched,
            checkedAt = Instant.now(),
            route = routeName(),
            warning = if (j.optString("agent_error") == "auth") AGENT_AUTH else null,
        )
    }

    suspend fun wake() { call("POST", "/api/wake") }

    /** action: shutdown | restart | sleep */
    suspend fun power(action: String) { call("POST", "/api/power", JSONObject().put("action", action)) }

    suspend fun schedule(minutes: Int, action: String = "shutdown") {
        call("POST", "/api/schedule", JSONObject().put("minutes", minutes).put("action", action))
    }

    suspend fun cancelSchedule() { call("DELETE", "/api/schedule") }
}
