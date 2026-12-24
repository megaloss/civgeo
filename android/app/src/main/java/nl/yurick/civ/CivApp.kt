package nl.yurick.civ

import android.app.Application
import nl.yurick.civ.data.MapLibreAuth
import org.maplibre.android.MapLibre
import org.maplibre.android.module.http.HttpRequestUtil

class CivApp : Application() {
    override fun onCreate() {
        super.onCreate()
        MapLibre.getInstance(this)
        HttpRequestUtil.setOkHttpClient(MapLibreAuth.createOkHttpClient())
    }
}
