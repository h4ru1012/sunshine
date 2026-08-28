package com.h4ru.pwrd.android

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.tooling.preview.Preview
import com.h4ru.pwrd.android.ui.theme.PwrdTheme
import androidx.compose.material3.Button
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.net.URL
import java.net.HttpURLConnection

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            PwrdTheme {
                Scaffold(modifier = Modifier.fillMaxSize()) { innerPadding ->
                    Button1(Modifier.padding(innerPadding))
                }
            }
        }
    }
}

@Composable
fun Button1(modifier: Modifier = Modifier) {
    var status by remember { mutableStateOf("대기중") }
    val scope = rememberCoroutineScope()
    Column(modifier = modifier) {
        Button(onClick = {
            status = "요청중..."
            scope.launch {
                status = sendPower("suspend")
            }
        }) {
            Text("절전")
        }
        Text(status)
    }
}

suspend fun sendPower(action: String): String {
    return withContext(Dispatchers.IO) {
        try {
            val url = URL("http://10.118.90.218:8765/power/$action")
            val conn = url.openConnection() as HttpURLConnection
            conn.requestMethod = "POST"
            conn.setRequestProperty("x-token", "")
            conn.connectTimeout = 3000
            conn.readTimeout = 3000
            val code = conn.responseCode
            conn.disconnect()
            "응답: $code"
        } catch (e: Exception) {
            "에러: $e"
        }
    }
}

@Preview(showBackground = true)
@Composable
fun GreetingPreview() {
    PwrdTheme {
        Button1()
    }
}