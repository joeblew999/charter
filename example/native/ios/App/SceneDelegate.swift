import HotwireNative
import UIKit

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

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        window = UIWindow(windowScene: windowScene)
        window?.rootViewController = tabBarController
        window?.makeKeyAndVisible()
        Hotwire.config.pathConfiguration.delegate = self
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
        guard let tabs = settings["tabs"] as? [[String: String]], tabs != shown else { return }
        shown = tabs
        tabBarController.load(tabs.map { tab in
            HotwireTab(title: tab["title"] ?? "", image: UIImage(systemName: tab["symbol"] ?? ""), url: Place.url(tab["url"] ?? "/"))
        })
    }
}
