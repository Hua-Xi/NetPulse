plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

val releaseVersion = rootProject.file("../VERSION").readText().trim()
val targetAbis = if (providers.gradleProperty("netpulseArm64Only").orNull == "true")
    setOf("arm64-v8a") else setOf("arm64-v8a", "armeabi-v7a")

android {
    namespace = "org.netpulse.mobile"
    compileSdk = 34
    defaultConfig {
        val fieldTest = providers.gradleProperty("netpulseFieldTest").orNull == "true"
        applicationId = if (fieldTest) "org.netpulse.mobile.fieldtest" else "org.netpulse.mobile"
        manifestPlaceholders["netpulseAppName"] = if (fieldTest) "NetPulse 现场测试 · $releaseVersion" else "NetPulse Mobile · $releaseVersion"
        minSdk = 23
        targetSdk = 34
        versionCode = 22
        versionName = releaseVersion
        ndk { abiFilters += targetAbis }
    }
    signingConfigs {
        getByName("debug") {
            enableV1Signing = true
            enableV2Signing = true
        }
        create("release") {
            enableV1Signing = true
            enableV2Signing = true
            providers.environmentVariable("NETPULSE_RELEASE_STORE_FILE").orNull?.let { path ->
                storeFile = file(path)
                storePassword = providers.environmentVariable("NETPULSE_RELEASE_STORE_PASSWORD").get()
                keyAlias = providers.environmentVariable("NETPULSE_RELEASE_KEY_ALIAS").get()
                keyPassword = providers.environmentVariable("NETPULSE_RELEASE_KEY_PASSWORD").get()
            }
        }
    }
    buildTypes {
        release {
            signingConfig = signingConfigs.getByName("release").takeIf { it.storeFile != null }
        }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    packaging.jniLibs {
        useLegacyPackaging = true
        keepDebugSymbols += "**/libnetpulse_core.so"
    }
}

dependencies {
    implementation(project(":usbserial"))
    implementation("androidx.activity:activity:1.9.3")
    implementation("androidx.core:core:1.13.1")
    implementation("androidx.exifinterface:exifinterface:1.3.7")
    implementation("com.google.zxing:core:3.5.3")
    testImplementation("junit:junit:4.13.2")
    testImplementation("com.squareup.okhttp3:mockwebserver:3.14.9")
    testImplementation("com.vaadin.external.google:android-json:0.0.20131108.vaadin1")
}

val verifyOfflineBundle by tasks.registering {
    doLast {
        (listOf("assets/www/index.html") + targetAbis.map { "jniLibs/$it/libnetpulse_core.so" }).forEach {
            require(file("src/main/$it").isFile) { "缺少 $it，请先运行 scripts/build-android.ps1" }
        }
    }
}
tasks.named("preBuild") { dependsOn(verifyOfflineBundle) }
