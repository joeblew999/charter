import HotwireNative
import UIKit
import WebKit

/// Where the app is, and in which language.
enum Place {
    /// The Worker: the address charter run app:ios gave the app (-StartURL: the running charter dev's, or the deployed
    /// Worker's), which it keeps, so that the app opened again by anyone is where it was; else the deployed one it was
    /// built with (CharterURL, charter.toml's url).
    static let worker: URL = {
        let defaults = UserDefaults.standard
        if let given = defaults.volatileDomain(forName: UserDefaults.argumentDomain)["StartURL"] as? String {
            defaults.set(given, forKey: "CharterAddress")
        }
        return URL(string: defaults.string(forKey: "CharterAddress") ?? Bundle.main.object(forInfoDictionaryKey: "CharterURL") as? String ?? "")!
    }()

    /// The app's language, as iOS resolves it: the one chosen for this app in its Settings (Language), else the
    /// phone's first that the app has. Its languages are the app's catalogs, which charter writes into Info.plist.
    static let localization = Bundle.main.preferredLocalizations.first ?? ""

    /// That language's prefix of the Worker's addresses ("/", "/de/"), as the Worker's path configuration says it.
    static var language = "/"

    /// A path of the Worker's, as an address.
    static func url(_ path: String) -> URL {
        URL(string: path, relativeTo: worker)!.absoluteURL
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private lazy var tabBarController = HotwireTabBarController()
    private var shown: [[String: String]] = []
    private var tabs: [HotwireTab] = []
    /// The session's cookie as it was last seen: nil until the Worker has named it.
    private var session: String?

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        window = UIWindow(windowScene: windowScene)
        window?.rootViewController = tabBarController
        window?.makeKeyAndVisible()
        Hotwire.config.pathConfiguration.delegate = self
        WKWebsiteDataStore.default().httpCookieStore.add(self)
        configure()
    }

    /// The app's path configuration, which the Worker writes in the app's language: its tabs and its languages
    /// (settings), and how an address is shown (rules).
    private func configure() {
        Hotwire.loadPathConfiguration(from: [.server(Place.url(Place.language + "__charter/native/ios.json"))])
    }

    private var settings: [String: AnyHashable] {
        Hotwire.config.pathConfiguration.settings
    }
}

extension SceneDelegate: PathConfigurationDelegate {
    /// The app's language first: in another, the configuration is asked for again in the app's own, whose prefix
    /// the Worker says among its languages. Then the tabs, as the Worker says them; made again only when they changed.
    func pathConfigurationDidUpdate() {
        let languages = settings["languages"] as? [[String: String]] ?? []
        if let mine = languages.first(where: { $0["id"] == Place.localization })?["url"], mine != Place.language {
            Place.language = mine
            configure()
            return
        }
        if session == nil {
            WKWebsiteDataStore.default().httpCookieStore.getAllCookies { [weak self] cookies in
                guard let self, self.session == nil else { return }
                self.session = self.sessionCookie(in: cookies)
            }
        }
        guard let given = settings["tabs"] as? [[String: String]], given != shown else { return }
        shown = given
        tabs = given.map { tab in
            HotwireTab(title: tab["title"] ?? "", image: UIImage(systemName: tab["symbol"] ?? ""), url: Place.url(tab["url"] ?? "/"))
        }
        tabBarController.load(tabs)
    }
}

extension SceneDelegate: WKHTTPCookieStoreObserver {
    /// Who is signed in is the session's cookie, which the Worker names (session_cookie). When it changes (signed in,
    /// signed out, the account gone), every other tab goes back to its first page and loads it again, so none shows the
    /// app as it was for someone else; the tab where it changed shows it already.
    func cookiesDidChange(in cookieStore: WKHTTPCookieStore) {
        cookieStore.getAllCookies { [weak self] cookies in
            guard let self, let was = self.session else { return }
            let now = self.sessionCookie(in: cookies)
            guard let now, now != was else { return }
            self.session = now
            let active = self.tabBarController.activeNavigator
            for tab in self.tabs {
                guard let navigator = self.tabBarController.navigator(for: tab), navigator !== active else { continue }
                navigator.clearAll()
                navigator.reload()
            }
        }
    }

    /// The session's cookie for the Worker's host ("" when nobody is signed in), nil until the Worker has named it.
    private func sessionCookie(in cookies: [HTTPCookie]) -> String? {
        guard let name = settings["session_cookie"] as? String else { return nil }
        let host = Place.worker.host() ?? ""
        return cookies.first { $0.name == name && $0.domain.trimmingCharacters(in: ["."]) == host }?.value ?? ""
    }
}

/// A screen of the app: Hotwire Native's own, whose bar's title follows the page's as it changes. charter/native gives
/// a page its heading for a title as it is put in place, which Hotwire Native reads once, and a page loaded again
/// (another tab shown again for whoever signed in) can be read before that.
final class Screen: HotwireWebViewController {
    private var watching: NSKeyValueObservation?

    override func visitableDidActivateWebView(_ webView: WKWebView) {
        super.visitableDidActivateWebView(webView)
        watching = webView.observe(\.title, options: [.new]) { [weak self] web, _ in
            if let title = web.title, !title.isEmpty { self?.navigationItem.title = title }
        }
    }

    override func visitableWillDeactivateWebView() {
        watching = nil
        super.visitableWillDeactivateWebView()
    }
}
