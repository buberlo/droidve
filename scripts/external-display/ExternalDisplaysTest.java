package de.droidve.app;

/** Desktop JVM checks for the experimental external-display policy. */
public final class ExternalDisplaysTest {
    private static int failures;

    public static void main(String[] args) {
        ExternalDisplays.Candidate tablet = new ExternalDisplays.Candidate(0, true, false, ExternalDisplays.STATE_ON, "tablet");
        ExternalDisplays.Candidate hdmi = new ExternalDisplays.Candidate(2, true, true, ExternalDisplays.STATE_ON, "HDMI");
        ExternalDisplays.Candidate virtual = new ExternalDisplays.Candidate(3, true, false, ExternalDisplays.STATE_ON, "virtual");
        ExternalDisplays.Candidate off = new ExternalDisplays.Candidate(4, true, true, 1, "off");
        ExternalDisplays.Candidate invalid = new ExternalDisplays.Candidate(5, false, true, ExternalDisplays.STATE_ON, "gone");

        check("no displays", ExternalDisplays.pick(null) == null);
        check("tablet only", ExternalDisplays.pick(new ExternalDisplays.Candidate[]{tablet}) == null);
        check("prefers presentation", ExternalDisplays.pick(new ExternalDisplays.Candidate[]{tablet, virtual, hdmi}) == hdmi);
        check("falls back to other secondary", ExternalDisplays.pick(new ExternalDisplays.Candidate[]{tablet, virtual}) == virtual);
        check("ignores off and invalid", ExternalDisplays.pick(new ExternalDisplays.Candidate[]{tablet, off, invalid}) == null);

        check("no route", ExternalDisplays.route(null, true) == ExternalDisplays.Route.NONE);
        check("activity route", ExternalDisplays.route(hdmi, true) == ExternalDisplays.Route.ACTIVITY);
        check("presentation fallback", ExternalDisplays.route(hdmi, false) == ExternalDisplays.Route.PRESENTATION);

        check("idle stays idle", ExternalDisplays.afterDisconnect(ExternalDisplays.Session.IDLE, 2, 2)
                == ExternalDisplays.Session.IDLE);
        check("unplug falls back", ExternalDisplays.afterDisconnect(ExternalDisplays.Session.SHOWING, 2, 2)
                == ExternalDisplays.Session.FALLBACK);
        check("other display ignored", ExternalDisplays.afterDisconnect(ExternalDisplays.Session.SHOWING, 2, 3)
                == ExternalDisplays.Session.SHOWING);

        check("windows path", "pocketnt".equals(ExternalDisplays.localLaunchPath("windows", "Windows 11")));
        check("apple path", "idroid/macOS".equals(ExternalDisplays.localLaunchPath("macos", "macOS")));
        check("linux has no native path", ExternalDisplays.localLaunchPath("debian", "Debian").isEmpty());
        check("native apple class", ExternalDisplays.nativeGuest("dev.idroid.panel.MainActivity"));
        check("native windows class", ExternalDisplays.nativeGuest("com.pocketnt.app.PanelActivity"));
        check("dashboard is not native guest", !ExternalDisplays.nativeGuest("de.droidve.app.DashboardActivity"));
        check("droidx desktop", ExternalDisplays.webConsole("guest", "desktop"));
        check("linux console", ExternalDisplays.webConsole("guest", "console"));
        check("summary is not a console", !ExternalDisplays.webConsole("guest", "summary"));

        if (failures != 0) {
            System.err.println(failures + " external-display checks failed");
            System.exit(1);
        }
        System.out.println("external-display checks passed");
    }

    private static void check(String name, boolean ok) {
        if (!ok) {
            failures++;
            System.err.println("FAIL " + name);
        }
    }
}
