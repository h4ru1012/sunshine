package com.h4ru.sunshine

import android.content.Context
import android.util.Base64
import org.json.JSONObject
import java.io.ByteArrayInputStream
import java.io.File
import java.security.KeyFactory
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.security.spec.PKCS8EncodedKeySpec

/**
 * Everything the app needs to reach the relay. Comes from a one-time setup file
 * (sunshine-setup.json) made on the PC, and is kept only in the app's private storage.
 */
data class SunshineConfig(
    val host: String,          // sunshine.h4ru.xyz
    val lan: String?,          // relay address inside home Wi-Fi (router has no NAT loopback)
    val vpn: String?,          // relay address over WireGuard
    val token: String,
    val certDer: ByteArray,    // client certificate (X.509 DER)
    val keyDer: ByteArray,     // client private key (PKCS#8 DER)
    val pcName: String,
) {
    val certificate: X509Certificate by lazy {
        CertificateFactory.getInstance("X.509")
            .generateCertificate(ByteArrayInputStream(certDer)) as X509Certificate
    }

    fun toJson(): JSONObject = JSONObject().apply {
        put("v", 1)
        put("host", host)
        put("lan", lan ?: "")
        put("vpn", vpn ?: "")
        put("token", token)
        put("cert", Base64.encodeToString(certDer, Base64.NO_WRAP))
        put("key", Base64.encodeToString(keyDer, Base64.NO_WRAP))
        put("name", pcName)
    }

    companion object {
        private const val FILE = "config.json"

        /** Parses and checks a setup file; throws IllegalArgumentException with a Korean message. */
        fun parse(text: String, checkExpiry: Boolean = true): SunshineConfig {
            val o = try {
                JSONObject(text)
            } catch (e: Exception) {
                throw IllegalArgumentException("설정 파일 형식이 아니에요.")
            }
            fun str(k: String) = o.optString(k, "").trim().ifEmpty { null }
            val host = str("host") ?: throw IllegalArgumentException("주소(host)가 없어요.")
            val token = str("token") ?: throw IllegalArgumentException("토큰이 없어요.")
            val cert = str("cert") ?: throw IllegalArgumentException("인증서가 없어요.")
            val key = str("key") ?: throw IllegalArgumentException("인증서 키가 없어요.")
            fun b64(v: String) = try {
                Base64.decode(v, Base64.DEFAULT)
            } catch (e: IllegalArgumentException) {
                throw IllegalArgumentException("설정 파일의 인증서가 깨졌어요.")
            }
            val c = SunshineConfig(
                host = host,
                lan = str("lan"),
                vpn = str("vpn"),
                token = token,
                certDer = b64(cert),
                keyDer = b64(key),
                pcName = str("name") ?: "내 PC",
            )
            // Fail now, not on the first request.
            try {
                val cert509 = c.certificate
                if (checkExpiry) cert509.checkValidity()
                KeyFactory.getInstance("EC").generatePrivate(PKCS8EncodedKeySpec(c.keyDer))
            } catch (e: Exception) {
                throw IllegalArgumentException("인증서를 읽을 수 없어요: ${e.message}")
            }
            return c
        }

        fun load(ctx: Context): SunshineConfig? {
            val f = File(ctx.filesDir, FILE)
            if (!f.exists()) return null
            return try {
                // An expired certificate still loads, so the app can say so instead of looking brand new.
                parse(f.readText(), checkExpiry = false)
            } catch (e: Exception) {
                null
            }
        }

        fun save(ctx: Context, c: SunshineConfig) {
            val tmp = File(ctx.filesDir, "$FILE.tmp")
            tmp.writeText(c.toJson().toString())
            if (!tmp.renameTo(File(ctx.filesDir, FILE))) throw java.io.IOException("설정을 저장하지 못했어요.")
        }

        fun clear(ctx: Context) {
            File(ctx.filesDir, FILE).delete()
            File(ctx.filesDir, "$FILE.tmp").delete()
        }
    }
}
