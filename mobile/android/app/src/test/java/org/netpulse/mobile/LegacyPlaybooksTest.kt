package org.netpulse.mobile

import org.junit.Assert.*
import org.junit.Test
import java.io.File

class LegacyPlaybooksTest {
    @Test fun exactPrivateOriginsOnly() {
        assertEquals("http://127.0.0.1:41000",LegacyPlaybooks.origin("http://127.0.0.1:41000/"))
        for (input in listOf("http://127.0.0.1:0","http://127.0.0.1:65536","http://127.0.0.1:00003",
            "https://127.0.0.1:42","http://localhost:42","http://127.0.0.1:42@other","http://127.0.0.1:42/a")) {
            assertNull(input,LegacyPlaybooks.origin(input))
        }
    }
    @Test fun parseWholeLibraryBeforeAddingAndRetainUnicode() {
        val tree="""[{"name":"机房 西侧","start":"a"}]"""
        val parsed=LegacyPlaybooks.legacyObjects(tree)
        assertEquals("机房 西侧",parsed.single().getString("name"))
        for(bad in listOf("[{},null]","[] trailing","{}","[")) {
            assertTrue(runCatching { LegacyPlaybooks.legacyObjects(bad) }.isFailure)
        }
        assertEquals(LegacyPlaybooks.fingerprint(parsed.single().toString()), LegacyPlaybooks.fingerprint(LegacyPlaybooks.legacyObjects(tree).single().toString()))
    }
    @Test fun compactedOriginTableHandlesPrefixKeysAndSnappyCopies() {
        assertArrayEquals("abcabcabc".toByteArray(),LegacyOriginIndex.expand(byteArrayOf(9,8,97,98,99,22,3,0)))
        assertTrue(runCatching { LegacyOriginIndex.expand(byteArrayOf(9,22,5,0)) }.isFailure)
        fun entry(common:Int,key:ByteArray,value:ByteArray)=byteArrayOf(common.toByte(),key.size.toByte(),value.size.toByte())+key+value
        val tail=byteArrayOf(0,0,0,0,1,0,0,0)
        val prefix="META:http://127.0.0.1:".toByteArray()
        val key=prefix+"41001".toByteArray()+ByteArray(8)
        val data=entry(0,key,ByteArray(0))+entry(prefix.size,"41002".toByteArray()+ByteArray(8),ByteArray(0))+tail
        // A literal-only Snappy stream for the complete data block.
        val enc=if(data.size<=60) byteArrayOf(data.size.toByte(), ((data.size-1)*4).toByte())+data
            else byteArrayOf(data.size.toByte(),240.toByte(),(data.size-1).toByte())+data
        val stored=enc+byteArrayOf(1,0,0,0,0)
        val index=entry(0,byteArrayOf(122),byteArrayOf(0,enc.size.toByte()))+tail
        val footer=ByteArray(40).apply{this[2]=stored.size.toByte();this[3]=index.size.toByte()}+
            byteArrayOf(0x57,0xfb.toByte(),0x80.toByte(),0x8b.toByte(),0x24,0x75,0x47,0xdb.toByte())
        val f=File.createTempFile("origin-table",".ldb")
        try {
            f.writeBytes(stored+index+ByteArray(5)+footer)
            val origins=mutableSetOf<String>()
            LegacyOriginIndex.origins(f,16384){origins.add(it)}
            assertEquals(setOf("http://127.0.0.1:41001","http://127.0.0.1:41002"),origins)
        } finally { f.delete() }
    }
    @Test fun leveldbOriginPrefixesSpanReadBoundariesAndRejectArbitraryLinks() {
        val f=File.createTempFile("origin-index",".log")
        try {
            f.writeText("x".repeat(32744)+"_http://127.0.0.1:50035\u0000some-key "+
                "META:http://127.0.0.1:45001\u0002 abc http://127.0.0.1:45003 "+
                "_http://127.0.0.1:12080.attacker.example\u0000")
            val ports=mutableSetOf<String>()
            LegacyPlaybooks.readIndexOrigins(f,f.length()){ports.add(it)}
            assertEquals(setOf("http://127.0.0.1:50035","http://127.0.0.1:45001"),ports)
        } finally { f.delete() }
    }
}
