package ch.collarpet.familiar;

import java.util.Locale;

final class Language {
    private Language() {}
    static boolean german(String preference) {
        return preference.isEmpty() ? Locale.getDefault().getLanguage().equals("de") : preference.equals("de");
    }
    static String text(String en, String de) {
        return german("") ? de : en;
    }
}
