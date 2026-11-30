import HotwireNative
import UIKit

/// The app's tabs: the ways to its pages that the header has in a browser, and the account, whose page has what a
/// reader chooses of the app (the language, the theme).
extension HotwireTab {
    static let all: [HotwireTab] = [
        HotwireTab(title: "Notes", image: UIImage(systemName: "note.text")!, url: rootURL),
        HotwireTab(title: "Built", image: UIImage(systemName: "hammer")!, url: rootURL.appending(path: "built/")),
        HotwireTab(title: "Docs", image: UIImage(systemName: "book")!, url: rootURL.appending(path: "docs/")),
        HotwireTab(title: "Account", image: UIImage(systemName: "person.crop.circle")!, url: rootURL.appending(path: "account/")),
    ]
}
