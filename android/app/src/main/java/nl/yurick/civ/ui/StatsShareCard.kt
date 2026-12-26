package nl.yurick.civ.ui

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.Typeface
import androidx.core.content.FileProvider
import nl.yurick.civ.R
import nl.yurick.civ.data.PlayerStatsDto
import java.io.File
import java.io.FileOutputStream
import java.util.Locale

object StatsShareCard {
    fun sharePlayerStatsCard(context: Context, stats: PlayerStatsDto, factionName: String) {
        val bitmap = renderCard(context, stats, factionName)
        val outDir = File(context.cacheDir, "shared").apply { mkdirs() }
        val file = File(outDir, "civgeo_stats_${stats.username.replace(Regex("[^A-Za-z0-9_-]"), "_")}.png")
        FileOutputStream(file).use { out ->
            bitmap.compress(Bitmap.CompressFormat.PNG, 95, out)
        }
        bitmap.recycle()

        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
        val kmStr = String.format(Locale.US, "%.2f", stats.walkedMeters / 1000.0)
        val intent = Intent(Intent.ACTION_SEND).apply {
            type = "image/png"
            putExtra(Intent.EXTRA_STREAM, uri)
            putExtra(
                Intent.EXTRA_TEXT,
                "My CivGeo journey: ${stats.username} — Era ${stats.era} ${stats.eraName}, $kmStr km walked, ${stats.relicsCollected}/${stats.relicsTotal} Relics! civ.yurick.nl",
            )
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        val chooser = Intent.createChooser(intent, "Share your CivGeo stats")
        context.startActivity(chooser)
    }

    private fun renderCard(context: Context, stats: PlayerStatsDto, factionName: String): Bitmap {
        val w = 1080
        val h = 1350
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val c = Canvas(bmp)

        // Warm parchment background gradient
        val bgPaint = Paint().apply {
            shader = LinearGradient(
                0f, 0f, 0f, h.toFloat(),
                Color.parseColor("#FBF4E0"),
                Color.parseColor("#E6D3AE"),
                Shader.TileMode.CLAMP,
            )
        }
        c.drawRect(0f, 0f, w.toFloat(), h.toFloat(), bgPaint)

        // Ornate double border
        val borderPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            color = Color.parseColor("#4A3520")
            strokeWidth = 10f
        }
        c.drawRoundRect(RectF(36f, 36f, w - 36f, h - 36f), 40f, 40f, borderPaint)
        borderPaint.color = Color.parseColor("#C99645")
        borderPaint.strokeWidth = 5f
        c.drawRoundRect(RectF(56f, 56f, w - 56f, h - 56f), 30f, 30f, borderPaint)

        // Header banner
        val titlePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#3E2A1A")
            textAlign = Paint.Align.CENTER
            textSize = 44f
            typeface = Typeface.create(Typeface.SERIF, Typeface.BOLD)
        }
        c.drawText("CIVGEO • CHRONICLE", w / 2f, 128f, titlePaint)

        // Avatar pedestal + Kin sprite
        val circlePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#FFFDF4")
            style = Paint.Style.FILL
        }
        c.drawCircle(w / 2f, 290f, 122f, circlePaint)
        borderPaint.color = Color.parseColor("#C99645")
        borderPaint.strokeWidth = 8f
        c.drawCircle(w / 2f, 290f, 122f, borderPaint)

        val spriteRes = stats.avatarSpriteKey.takeIf { it.isNotBlank() }?.let { KinCatalog.drawableRes(it) }
            ?: R.drawable.struct_hut
        val avatarBmp = BitmapFactory.decodeResource(context.resources, spriteRes)
        if (avatarBmp != null) {
            val dest = Rect(w / 2 - 96, 290 - 96, w / 2 + 96, 290 + 96)
            c.drawBitmap(avatarBmp, null, dest, Paint(Paint.FILTER_BITMAP_FLAG))
        }

        // Username & Era pill
        val namePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#3E2A1A")
            textAlign = Paint.Align.CENTER
            textSize = 68f
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        }
        c.drawText(stats.username, w / 2f, 495f, namePaint)

        val subPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#6B5038")
            textAlign = Paint.Align.CENTER
            textSize = 34f
        }
        val kinPart = if (stats.kinName.isNotBlank()) "${stats.kinName} • " else ""
        c.drawText("$kinPart$factionName", w / 2f, 548f, subPaint)

        val pillRect = RectF(210f, 580f, w - 210f, 650f)
        val pillPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.parseColor("#3E2A1A") }
        c.drawRoundRect(pillRect, 35f, 35f, pillPaint)
        val pillText = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#FFD448")
            textAlign = Paint.Align.CENTER
            textSize = 34f
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        }
        c.drawText("Era ${stats.era}: ${stats.eraName}  •  ${stats.eraScore} Era", w / 2f, 627f, pillText)

        // 2x4 stat tiles grid
        val kmStr = String.format(Locale.US, "%.2f km", stats.walkedMeters / 1000.0)
        val tiles = listOf(
            "WALKED" to kmStr,
            "STREAK" to "${stats.streakDays} days",
            "HEXES" to "${stats.hexesDiscovered} (${stats.firstDiscoveries} 1st)",
            "RELICS" to "${stats.relicsCollected} / ${stats.relicsTotal}",
            "TECHS" to "${stats.techsUnlocked} / ${stats.techsTotal}",
            "BUILT" to "${stats.structuresBuilt} (${stats.structuresStewarded} stw)",
            "CALAMITIES" to "${stats.calamitiesFixed} fixed",
            "TRAILS" to "${stats.trailsCompleted} done",
        )
        val tileW = 445f
        val tileH = 118f
        val startX = 82f
        val startY = 700f
        val gapX = 26f
        val gapY = 24f

        val tileFill = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.parseColor("#FFFDF4") }
        val tileStroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            color = Color.parseColor("#D4A359")
            strokeWidth = 3f
        }
        val tileLabelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#8A6B46")
            textSize = 24f
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        }
        val tileValPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#3E2A1A")
            textSize = 40f
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        }

        tiles.forEachIndexed { idx, (label, value) ->
            val col = idx % 2
            val row = idx / 2
            val left = startX + col * (tileW + gapX)
            val top = startY + row * (tileH + gapY)
            val r = RectF(left, top, left + tileW, top + tileH)
            c.drawRoundRect(r, 22f, 22f, tileFill)
            c.drawRoundRect(r, 22f, 22f, tileStroke)
            c.drawText(label, left + 26f, top + 40f, tileLabelPaint)
            c.drawText(value, left + 26f, top + 92f, tileValPaint)
        }

        // Footer
        val footerPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = Color.parseColor("#6B5038")
            textAlign = Paint.Align.CENTER
            textSize = 28f
        }
        c.drawText("Explore • Build • Walk the Polders  •  civ.yurick.nl", w / 2f, 1284f, footerPaint)
        return bmp
    }
}
