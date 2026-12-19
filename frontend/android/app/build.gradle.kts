import java.io.FileInputStream
import java.util.Properties

plugins {
    id("com.android.application")
    id("kotlin-android")
    // The Flutter Gradle Plugin must be applied after the Android and Kotlin Gradle plugins.
    id("dev.flutter.flutter-gradle-plugin")
}

// Release signing (user-testing ticket 09): the key itself lives in
// android/keystore/hyfae-release.keystore, described by an untracked
// android/key.properties - both gitignored already (android/.gitignore
// covers key.properties and **/*.keystore; the keystore directory is
// listed there too). The `signingConfigs.getByName("debug")` line this
// file used to carry is DELETED rather than kept as a fallback: a
// "release" anyone can produce without the project key is not an
// artifact testers should be asked to trust. One-time keystore
// generation and the four-property file are documented in
// docs/building.md.
val keystorePropertiesFile = rootProject.file("key.properties")
val keystoreProperties = Properties().apply {
    if (keystorePropertiesFile.exists()) {
        load(FileInputStream(keystorePropertiesFile))
    }
}
// The missing-key throw below is guarded on the task list instead of
// evaluated unconditionally: buildTypes blocks run for `assembleDebug`
// too, and a debug build has no business requiring a key it will never
// use. A task name containing "release" is what `flutter build apk`
// (default release) ends up invoking.
val isReleaseBuild = gradle.startParameter.taskNames.any {
    it.contains("release", ignoreCase = true)
}
// HTTPS App Links need a real associated domain. Defaults match the tagged
// Pages deployment; self-hosted builds override either value.
val hyfaeLinkHost = System.getenv("HYFAE_LINK_HOST")
    ?: (project.findProperty("HYFAE_LINK_HOST") as String?)
    ?: "nod3zer0.github.io"
val hyfaeLinkPath = System.getenv("HYFAE_LINK_PATH")
    ?: (project.findProperty("HYFAE_LINK_PATH") as String?)
    ?: "/hyfae_v2/p/"

android {
    // One id for the project (ticket 09). It replaced
    // com.example.frontend, which two testers could install under without
    // anyone - least of all a bug report - being able to tell whose build
    // is whose. namespace and applicationId move together so the Kotlin
    // package (app/src/main/kotlin/app/hyfae/) and the installed id read
    // as one name.
    namespace = "app.hyfae"
    compileSdk = flutter.compileSdkVersion
    ndkVersion = flutter.ndkVersion

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_11
        targetCompatibility = JavaVersion.VERSION_11
    }

    kotlinOptions {
        jvmTarget = JavaVersion.VERSION_11.toString()
    }

    defaultConfig {
        applicationId = "app.hyfae"
        // You can update the following values to match your application needs.
        // For more information, see: https://flutter.dev/to/review-gradle-config.
        minSdk = flutter.minSdkVersion
        targetSdk = flutter.targetSdkVersion
        versionCode = flutter.versionCode
        versionName = flutter.versionName
        manifestPlaceholders["hyfaeLinkHost"] = hyfaeLinkHost
        manifestPlaceholders["hyfaeLinkPath"] = hyfaeLinkPath
    }

    signingConfigs {
        create("release") {
            if (keystorePropertiesFile.exists()) {
                // rootProject.file, not file(): the properties file and
                // the keystore both sit under android/, while `file()`
                // here would resolve against android/app/.
                keyAlias = keystoreProperties["keyAlias"] as String
                keyPassword = keystoreProperties["keyPassword"] as String
                storeFile = rootProject.file(keystoreProperties["storeFile"] as String)
                storePassword = keystoreProperties["storePassword"] as String
            }
        }
    }

    buildTypes {
        release {
            if (isReleaseBuild && !keystorePropertiesFile.exists()) {
                throw GradleException(
                    "android/key.properties is missing: release artifacts must be " +
                        "signed with the project release key. Generate the keystore " +
                        "once and write the four-property file (docs/building.md); " +
                        "debug builds are unaffected.",
                )
            }
            if (keystorePropertiesFile.exists()) {
                signingConfig = signingConfigs.getByName("release")
            }
        }
    }
}

flutter {
    source = "../.."
}
