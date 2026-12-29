package app.mapdrop;

import android.graphics.Bitmap;
import android.media.Image;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.MediaMuxer;
import android.os.Build;
import java.io.File;
import java.io.IOException;
import java.nio.ByteBuffer;

/** Turns pictures into an MP4, one frame at a time, with the phone's own video encoder. */
final class Film {
    final File file;
    private final int w;
    private final int h;
    private final int fps;
    private final MediaCodec codec;
    private final MediaMuxer mux;
    private final MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
    private final int[] px;
    private final byte[] row;
    private int track = -1;
    private int frames;

    Film(File file, int w, int h, int fps) throws IOException {
        this.file = file;
        this.w = w;
        this.h = h;
        this.fps = fps;
        px = new int[w * h];
        row = new byte[w];
        MediaFormat f = MediaFormat.createVideoFormat("video/avc", w, h);
        f.setInteger(MediaFormat.KEY_COLOR_FORMAT, MediaCodecInfo.CodecCapabilities.COLOR_FormatYUV420Flexible);
        f.setInteger(MediaFormat.KEY_BIT_RATE, 9_000_000);
        f.setInteger(MediaFormat.KEY_FRAME_RATE, fps);
        f.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL, 1);
        f.setInteger(MediaFormat.KEY_COLOR_STANDARD, MediaFormat.COLOR_STANDARD_BT709);
        f.setInteger(MediaFormat.KEY_COLOR_RANGE, MediaFormat.COLOR_RANGE_LIMITED);
        f.setInteger(MediaFormat.KEY_COLOR_TRANSFER, MediaFormat.COLOR_TRANSFER_SDR_VIDEO);
        codec = MediaCodec.createEncoderByType("video/avc");
        MediaMuxer m = null;
        try {
            codec.configure(f, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
            m = new MediaMuxer(file.getPath(), MediaMuxer.OutputFormat.MUXER_OUTPUT_MPEG_4);
            codec.start();
        } catch (RuntimeException | IOException e) {
            codec.release();
            if (m != null) m.release();
            throw e;
        }
        mux = m;
    }

    void add(Bitmap b) throws IOException {
        if (b.getWidth() != w || b.getHeight() != h) throw new IOException("the picture is the wrong size");
        b.getPixels(px, 0, w, 0, 0, w, h);
        int i = input();
        int size = codec.getInputBuffer(i).capacity(); // asked first, as the image replaces the buffer
        Image im = codec.getInputImage(i);
        if (im == null) throw new IOException("the encoder gave nowhere to draw");
        Image.Plane[] p = im.getPlanes();
        luma(px, w, h, p[0].getBuffer(), p[0].getRowStride(), p[0].getPixelStride(), row);
        chroma(px, w, h, p[1].getBuffer(), p[1].getRowStride(), p[1].getPixelStride(), -26, -86, 112);
        chroma(px, w, h, p[2].getBuffer(), p[2].getRowStride(), p[2].getPixelStride(), 112, -102, -10);
        codec.queueInputBuffer(i, 0, size, at(frames++), 0);
        drain(false);
    }

    private long at(int frame) {
        return frame * 1_000_000L / fps;
    }

    private int input() throws IOException {
        for (int tries = 0; tries < 400; tries++) {
            int i = codec.dequeueInputBuffer(10_000);
            if (i >= 0) return i;
            drain(false);
        }
        throw new IOException("the encoder stopped answering");
    }

    /** Brightness, in the form video uses: 16 is black and 235 is white. */
    static void luma(int[] px, int w, int h, ByteBuffer to, int stride, int step, byte[] row) {
        for (int y = 0; y < h; y++) {
            for (int x = 0; x < w; x++) {
                int c = px[y * w + x];
                byte v = (byte) (((47 * (c >> 16 & 255) + 157 * (c >> 8 & 255) + 16 * (c & 255) + 128) >> 8) + 16);
                if (step == 1) row[x] = v;
                else to.put(y * stride + x * step, v);
            }
            if (step == 1) {
                to.position(y * stride);
                to.put(row, 0, w);
            }
        }
    }

    /** Colour, at half the size each way, as a mix of red, green and blue. */
    static void chroma(int[] px, int w, int h, ByteBuffer to, int stride, int step, int kr, int kg, int kb) {
        for (int y = 0; y < h / 2; y++) {
            for (int x = 0; x < w / 2; x++) {
                int a = px[2 * y * w + 2 * x], b = px[2 * y * w + 2 * x + 1], c = px[(2 * y + 1) * w + 2 * x], d = px[(2 * y + 1) * w + 2 * x + 1];
                int r = (a >> 16 & 255) + (b >> 16 & 255) + (c >> 16 & 255) + (d >> 16 & 255);
                int g = (a >> 8 & 255) + (b >> 8 & 255) + (c >> 8 & 255) + (d >> 8 & 255);
                int l = (a & 255) + (b & 255) + (c & 255) + (d & 255);
                to.put(y * stride + x * step, (byte) (((kr * r + kg * g + kb * l + 512) >> 10) + 128));
            }
        }
    }

    private void drain(boolean end) throws IOException {
        for (int idle = 0; idle < 400; ) {
            int i = codec.dequeueOutputBuffer(info, end ? 10_000 : 0);
            if (i == MediaCodec.INFO_TRY_AGAIN_LATER) {
                if (!end) return;
                idle++;
            } else if (i == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                track = mux.addTrack(codec.getOutputFormat());
                mux.start();
            } else if (i >= 0) {
                ByteBuffer b = codec.getOutputBuffer(i);
                if (b != null && info.size > 0 && track >= 0 && (info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) == 0) {
                    b.position(info.offset);
                    b.limit(info.offset + info.size);
                    mux.writeSampleData(track, b, info);
                }
                codec.releaseOutputBuffer(i, false);
                if ((info.flags & MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) return;
            }
        }
        throw new IOException("the encoder didn't finish");
    }

    /** Writes the end of the video. The file is ready when this returns. */
    void finish() throws IOException {
        if (frames == 0) throw new IOException("there's nothing in it");
        int i = input();
        codec.queueInputBuffer(i, 0, 0, at(frames), MediaCodec.BUFFER_FLAG_END_OF_STREAM);
        drain(true);
        codec.stop();
        codec.release();
        mux.stop();
        mux.release();
    }

    /** Gives up, and takes the unfinished file away. */
    void drop() {
        try {
            codec.release();
        } catch (RuntimeException e) {
            // it had stopped already
        }
        try {
            mux.release();
        } catch (RuntimeException e) {
            // nothing had been written
        }
        file.delete();
    }
}
