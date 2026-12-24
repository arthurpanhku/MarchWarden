import Foundation
import Security
import LocalAuthentication

@main
enum AccountDeviceTests {
    static func check(_ value: Bool, line: UInt = #line) throws {
        if !value { throw WardenAccountError("AccountDeviceTests failed at line \(line)") }
    }
    static func main() throws {
        let source = "warden-account-test-" + UUID().uuidString
        let destination = "warden-account-test-" + UUID().uuidString
        let credential = ["id": UUID().uuidString, "secret": UUID().uuidString]
        let kinds = CommandLine.arguments.contains("--biometric") ? ["automatic", "biometric"] : ["automatic"]
        // The default test binary is ad hoc; --biometric signs the test app
        // with the same entitlements as a provisioned Marchwarden build.
        let biometricStatus = WardenAccountKeychain.status(binding: source, kind: "biometric", expectedID: nil)
        try check(biometricStatus == (kinds.contains("biometric") ? "disabled" : "unsupported"))
        for kind in kinds {
            defer {
                try? WardenAccountKeychain.remove(binding: source, kind: kind)
                try? WardenAccountKeychain.remove(binding: destination, kind: kind)
            }
            let present = kind == "biometric" ? ["available", "authentication_required"] : ["available"]
            try WardenAccountKeychain.store(credential, binding: source, kind: kind)
            try check(present.contains(WardenAccountKeychain.status(binding: source, kind: kind, expectedID: credential["id"])))
            // The same server record at a new directory must not inherit the
            // old path's enrollment. Checking metadata must not prompt.
            try check(WardenAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"]) == "missing")
            let mismatched = WardenAccountKeychain.status(binding: source, kind: kind, expectedID: "other-id")
            try check(mismatched == "missing" || (kind == "biometric" && mismatched == "authentication_required"))
            try check(WardenAccountKeychain.status(binding: source, kind: kind, expectedID: nil) == "disabled")
            try WardenAccountKeychain.store(credential, binding: destination, kind: kind)
            try check(present.contains(WardenAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"])))
            if kind == "automatic" {
                let read = try WardenAccountKeychain.read(binding: destination, kind: kind)
                try check(read["id"] as? String == credential["id"])
                try check(read["secret"] as? String == credential["secret"])
            }
            try WardenAccountKeychain.remove(binding: destination, kind: kind)
            try check(WardenAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"]) == "missing")
            print("PASS: \(kind) binding, migration, metadata/authentication status, re-enrollment and removal")
        }
        // A legacy item without ID metadata remains compatible at its binding.
        try check(WardenAccountKeychain.availability(status: errSecSuccess, attributes: [:], expectedID: "legacy", kind: "automatic") == "available")
        for error in [errSecInteractionNotAllowed, errSecNotAvailable, errSecMissingEntitlement, errSecAuthFailed, errSecUserCanceled] {
            try check(WardenAccountKeychain.availability(status: error, attributes: nil, expectedID: "id", kind: "automatic") == "unavailable")
        }
        print("PASS: legacy metadata and transient/permission errors are not treated as missing credentials")
    }
}
