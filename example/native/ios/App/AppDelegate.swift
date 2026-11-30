import HotwireNative
import UIKit

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        // The path configuration (the tabs, the languages, how an address is shown) is the Worker's: SceneDelegate
        // asks for it in the app's language.
        Hotwire.config.backButtonDisplayMode = .minimal
        // Each screen's bar follows its page's title (Screen, beside SceneDelegate).
        Hotwire.config.defaultViewController = { url in Screen(url: url) }
        Hotwire.config.showDoneButtonOnModals = true
        return true
    }

    func application(_ application: UIApplication, configurationForConnecting connectingSceneSession: UISceneSession, options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        UISceneConfiguration(name: "Default Configuration", sessionRole: connectingSceneSession.role)
    }
}
