package nl.yurick.civ

import android.app.Application
import org.maplibre.android.MapLibre

class CivApp : Application() {
    override fun onCreate() {
        super.onCreate()
        MapLibre.getInstance(this)
    }
}
