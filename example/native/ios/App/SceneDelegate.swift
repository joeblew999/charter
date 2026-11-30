import HotwireNative
import UIKit

/// Where the app is: the running charter dev's address when charter run app:ios starts it (-StartURL), else the
/// deployed one it was built with (CharterURL, charter.toml's url).
let rootURL = URL(string: UserDefaults.standard.string(forKey: "StartURL") ?? Bundle.main.object(forInfoDictionaryKey: "CharterURL") as? String ?? "")!

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private let tabBarController = HotwireTabBarController()

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options connectionOptions: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        window = UIWindow(windowScene: windowScene)
        window?.rootViewController = tabBarController
        window?.makeKeyAndVisible()
        tabBarController.load(HotwireTab.all)
    }
}
