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

    /// The language the app is in, as its addresses' prefix ("/", "/de/"): the one chosen last, kept.
    static var language: String {
        get { UserDefaults.standard.string(forKey: "CharterLanguage") ?? "/" }
        set { UserDefaults.standard.set(newValue, forKey: "CharterLanguage") }
    }

    /// A path of the Worker's, as an address.
    static func url(_ path: String) -> URL {
        URL(string: path, relativeTo: worker)!.absoluteURL
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private lazy var tabBarController = HotwireTabBarController(navigatorDelegate: self)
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
    /// The tabs, as the Worker says them; made again only when they changed.
    func pathConfigurationDidUpdate() {
        guard let tabs = settings["tabs"] as? [[String: String]], tabs != shown else { return }
        shown = tabs
        tabBarController.load(tabs.map { tab in
            HotwireTab(title: tab["title"] ?? "", image: UIImage(systemName: tab["symbol"] ?? ""), url: Place.url(tab["url"] ?? "/"))
        })
    }
}

extension SceneDelegate: NavigatorDelegate {
    /// A link to the app in another language (the language list, the offer) changes the whole app's language, as a
    /// page load does in a browser: the tabs are made again in it, and nothing is pushed.
    func handle(proposal: VisitProposal, from navigator: Navigator) -> ProposalResult {
        guard proposal.url.host() == Place.worker.host() else { return .accept }
        let languages = (settings["languages"] as? [[String: String]] ?? []).compactMap { $0["url"] }
        let path = proposal.url.path(percentEncoded: false) + "/"
        let to = languages.filter { $0 != "/" && path.hasPrefix($0) }.max { $0.count < $1.count } ?? "/"
        guard to != Place.language else { return .accept }
        Place.language = to
        configure()
        return .reject
    }
}
