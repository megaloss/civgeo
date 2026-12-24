package nl.yurick.civ.data

import okhttp3.OkHttpClient

/**
 * Supplies the active JWT exclusively to MapLibre requests targeting the configured CivGeo API origin.
 * Never attaches Bearer tokens to third-party hosts (such as font glyph CDNs).
 */
object MapLibreAuth {
    @Volatile
    private var apiBaseUrl: String? = null

    @Volatile
    private var token: String? = null

    fun setCredentials(baseUrl: String, jwt: String?) {
        apiBaseUrl = baseUrl.trim().trimEnd('/').takeIf { it.isNotBlank() }
        token = jwt?.takeIf { it.isNotBlank() }
    }

    fun clear() {
        token = null
    }

    fun shouldAttachToken(requestUrl: String): Boolean {
        val base = apiBaseUrl ?: return false
        val jwt = token ?: return false
        if (jwt.isBlank()) return false
        return requestUrl == base || requestUrl.startsWith("$base/")
    }

    fun createOkHttpClient(): OkHttpClient {
        return OkHttpClient.Builder()
            .addInterceptor { chain ->
                val req = chain.request()
                val jwt = token
                if (!jwt.isNullOrBlank() && shouldAttachToken(req.url.toString())) {
                    val authed = req.newBuilder()
                        .header("Authorization", "Bearer $jwt")
                        .build()
                    chain.proceed(authed)
                } else {
                    chain.proceed(req)
                }
            }
            .build()
    }
}
