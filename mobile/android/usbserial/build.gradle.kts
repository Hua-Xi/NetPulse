plugins { id("com.android.library") }

android {
    namespace = "com.hoho.android.usbserial"
    compileSdk = 34
    defaultConfig { minSdk = 23 }
    buildFeatures { buildConfig = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies { implementation("androidx.annotation:annotation:1.9.1") }
