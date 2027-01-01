package nl.yurick.civ.audio

import android.content.Context
import android.media.AudioAttributes
import android.media.SoundPool
import nl.yurick.civ.R

enum class CivSound {
    WOOD_CHOP,
    WATER_SPLASH,
    STONE_CLINK,
    FOOD_HARVEST,
    SCIENCE_CHIME,
    TREASURE_SPARKLE,
    MILESTONE_FANFARE,
}

object SoundEffects {
    @Volatile
    private var pool: SoundPool? = null
    private val soundIds = mutableMapOf<CivSound, Int>()
    private val loadedIds = mutableSetOf<Int>()

    fun ensureInitialized(context: Context) {
        if (pool != null) return
        synchronized(this) {
            if (pool != null) return
            val attrs = AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_GAME)
                .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                .build()
            val sp = SoundPool.Builder()
                .setMaxStreams(3)
                .setAudioAttributes(attrs)
                .build()
            sp.setOnLoadCompleteListener { _, sampleId, status ->
                if (status == 0) {
                    synchronized(loadedIds) { loadedIds.add(sampleId) }
                }
            }
            val app = context.applicationContext
            soundIds[CivSound.WOOD_CHOP] = sp.load(app, R.raw.sfx_wood_chop, 1)
            soundIds[CivSound.WATER_SPLASH] = sp.load(app, R.raw.sfx_water_splash, 1)
            soundIds[CivSound.STONE_CLINK] = sp.load(app, R.raw.sfx_stone_clink, 1)
            soundIds[CivSound.FOOD_HARVEST] = sp.load(app, R.raw.sfx_food_harvest, 1)
            soundIds[CivSound.SCIENCE_CHIME] = sp.load(app, R.raw.sfx_science_chime, 1)
            soundIds[CivSound.TREASURE_SPARKLE] = sp.load(app, R.raw.sfx_treasure_sparkle, 1)
            soundIds[CivSound.MILESTONE_FANFARE] = sp.load(app, R.raw.sfx_milestone_fanfare, 1)
            pool = sp
        }
    }

    fun play(context: Context, sound: CivSound, enabled: Boolean, volume: Float = 0.85f) {
        if (!enabled) return
        val v = volume.coerceIn(0f, 1f)
        if (v <= 0.01f) return
        runCatching {
            ensureInitialized(context)
            val sp = pool ?: return
            val id = soundIds[sound] ?: return
            val ready = synchronized(loadedIds) { id in loadedIds }
            if (ready) {
                sp.play(id, v, v, 1, 0, 1.0f)
            }
        }
    }

    fun soundForResourceNode(node: String?): CivSound? = when (node) {
        "tree_oak", "tree_pine" -> CivSound.WOOD_CHOP
        "food_fish" -> CivSound.WATER_SPLASH
        "rock_boulder", "rock_quarry", "ore_coal" -> CivSound.STONE_CLINK
        "food_wheat", "food_berries", "food_cow" -> CivSound.FOOD_HARVEST
        "civic_study" -> CivSound.SCIENCE_CHIME
        else -> null
    }

    fun soundForStructureKind(kind: String): CivSound? = when (kind) {
        "farm" -> CivSound.FOOD_HARVEST
        "workshop" -> CivSound.STONE_CLINK
        "academy" -> CivSound.SCIENCE_CHIME
        "harbor" -> CivSound.WATER_SPLASH
        else -> null
    }
}
