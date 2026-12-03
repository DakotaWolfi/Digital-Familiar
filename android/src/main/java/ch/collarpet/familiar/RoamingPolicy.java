package ch.collarpet.familiar;

/** Coordinates are local to the usable part of one display. */
final class RoamingPolicy {
    static final int MAX_COMPANIONS = 4;
    private RoamingPolicy() {}

    static boolean visible(boolean permission, boolean interactive, boolean locked, boolean hidden) {
        return permission && interactive && !locked && !hidden;
    }

    static int limit(int pixels, int extent) {
        return Math.max(0, Math.min(pixels, extent));
    }

    static int normalized(int pixels, int extent) {
        return extent <= 0 ? 500 : Math.round(1000f * limit(pixels, extent) / extent);
    }

    static int frameDelay(String mode, boolean saver, boolean steady, boolean moving) {
        if (saver || steady) return moving && !saver ? 100 : 250;
        if ("full".equals(mode) && moving) return 42;
        return moving ? 100 : 250;
    }
}
