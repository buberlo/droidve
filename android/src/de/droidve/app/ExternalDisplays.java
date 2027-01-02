package de.droidve.app;

/**
 * Display selection and session rules for the experimental external-display
 * prototype. Kept free of Android framework types so the same checks can run
 * on a desktop JVM.
 */
public final class ExternalDisplays {
    public static final int DEFAULT_DISPLAY = 0;
    /** Matches {@code android.view.Display.STATE_ON}. */
    public static final int STATE_ON = 2;

    public enum Route { NONE, ACTIVITY, PRESENTATION }

    public enum Session { IDLE, SHOWING, FALLBACK }

    public static final class Candidate {
        public final int id;
        public final boolean valid;
        public final boolean presentation;
        public final int state;
        public final String name;

        public Candidate(int id, boolean valid, boolean presentation, int state, String name) {
            this.id = id;
            this.valid = valid;
            this.presentation = presentation;
            this.state = state;
            this.name = name == null ? "" : name;
        }

        public boolean secondary() {
            return valid && id != DEFAULT_DISPLAY && state == STATE_ON;
        }
    }

    private ExternalDisplays() {}

    /** Prefer a presentation-capable secondary display, otherwise the first live secondary display. */
    public static Candidate pick(Candidate[] displays) {
        if (displays == null) return null;
        Candidate presentation = null;
        Candidate other = null;
        for (Candidate display : displays) {
            if (display == null || !display.secondary()) continue;
            if (display.presentation) {
                if (presentation == null) presentation = display;
            } else if (other == null) {
                other = display;
            }
        }
        return presentation != null ? presentation : other;
    }

    public static Route route(Candidate display, boolean activityLaunchAllowed) {
        if (display == null || !display.secondary()) return Route.NONE;
        return activityLaunchAllowed ? Route.ACTIVITY : Route.PRESENTATION;
    }

    public static Session afterDisconnect(Session current, int showingId, int removedId) {
        if (current == null || current == Session.IDLE) return Session.IDLE;
        if (showingId == removedId) return Session.FALLBACK;
        return current;
    }

    public static boolean nativeGuest(String className) {
        if (className == null) return false;
        return className.startsWith("dev.idroid.panel.") || className.startsWith("com.pocketnt.app.");
    }

    public static boolean appleSystem(String name) {
        return "iOS".equals(name) || "iPadOS".equals(name) || "macOS".equals(name)
                || "watchOS".equals(name) || "tvOS".equals(name);
    }

    public static String localLaunchPath(String guestId, String guestName) {
        if ("windows".equals(guestId)) return "pocketnt";
        if (appleSystem(guestName)) return "idroid/" + guestName;
        return "";
    }

    public static boolean webConsole(String selectedType, String guestTab) {
        if ("guest".equals(selectedType))
            return "console".equals(guestTab) || "desktop".equals(guestTab);
        return false;
    }
}
