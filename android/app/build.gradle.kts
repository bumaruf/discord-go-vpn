import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
}

// Release signing comes from the environment, so no key lives in the repository. Without
// it the release is signed with the debug key, which installs but can't update an APK
// signed with another key.
val releaseKeystore: String? = System.getenv("ANDROID_KEYSTORE")

// A test build (test-build.yml) installs beside the real app instead of replacing it.
val testBuild = System.getenv("ANDROID_TEST_BUILD") == "1"

android {
    namespace = "io.github.bumaruf.discordgovpn"
    compileSdk = 35

    defaultConfig {
        applicationId = "io.github.bumaruf.discordgovpn"
        minSdk = 26
        targetSdk = 35
        versionCode = 1
        versionName = "1.0.0"
        if (testBuild) applicationIdSuffix = ".test"
        manifestPlaceholders["appLabel"] = if (testBuild) "Shade (teste)" else "@string/app_name"
    }

    signingConfigs {
        if (releaseKeystore != null) {
            create("release") {
                storeFile = file(releaseKeystore)
                storePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("ANDROID_KEY_ALIAS")
                keyPassword = System.getenv("ANDROID_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            // gomobile's JNI glue finds the bound classes by name.
            isMinifyEnabled = false
            signingConfig = signingConfigs.findByName("release") ?: signingConfigs.getByName("debug")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    implementation(files("libs/mobile.aar"))

    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.foundation)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.ui.tooling.preview)
    debugImplementation(libs.androidx.compose.ui.tooling)

    implementation(libs.androidx.camera.camera2)
    implementation(libs.androidx.camera.view)
    implementation(libs.androidx.camera.mlkit.vision)
    // The bundled model, not the Play Services one, so the reader works offline from the first run.
    implementation(libs.mlkit.barcode.scanning)
}
