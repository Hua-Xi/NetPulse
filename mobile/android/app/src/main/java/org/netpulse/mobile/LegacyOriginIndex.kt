package org.netpulse.mobile

import java.io.File
import java.io.RandomAccessFile

/** Read only origin names from Chromium's LevelDB SSTable keys. Values are never returned. */
internal object LegacyOriginIndex {
    private class Cursor(val bytes: ByteArray, var offset: Int = 0) {
        fun byte(): Int {
            require(offset < bytes.size)
            return bytes[offset++].toInt() and 255
        }
        fun integer(): Int {
            var value=0L
            for (shift in 0..28 step 7) {
                val b=byte()
                value=value or ((b and 127).toLong() shl shift)
                if (b < 128) { require(value<=Int.MAX_VALUE); return value.toInt() }
            }
            throw IllegalArgumentException("invalid integer")
        }
    }
    private const val blockLimit=6*1024*1024
    private data class Handle(val offset:Int,val size:Int)
    private fun handle(c:Cursor)=Handle(c.integer(),c.integer())
    internal fun expand(bytes:ByteArray):ByteArray {
        val c=Cursor(bytes)
        val n=c.integer()
        require(n in 0..blockLimit)
        val out=ByteArray(n)
        var pos=0
        while (pos<n) {
            val tag=c.byte()
            if ((tag and 3)==0) {
                val prefix=tag ushr 2
                var count=prefix+1
                if(prefix>=60) {
                    var length=0L
                    for(i in 0 until prefix-59) length=length or (c.byte().toLong() shl (i*8))
                    require(length<blockLimit)
                    count=length.toInt()+1
                }
                require(count<=n-pos && count<=bytes.size-c.offset)
                bytes.copyInto(out,pos,c.offset,c.offset+count)
                pos+=count; c.offset+=count
            } else {
                val kind=tag and 3
                val count=if(kind==1) 4+((tag ushr 2) and 7) else 1+(tag ushr 2)
                var distance=if(kind==1) ((tag and 224) shl 3).toLong() else 0L
                val width=if(kind==1) 1 else if(kind==2) 2 else 4
                for(i in 0 until width) distance=distance or (c.byte().toLong() shl (i*8))
                require(count<=n-pos && distance in 1..pos.toLong())
                repeat(count){out[pos]=out[pos-distance.toInt()];pos++}
            }
        }
        require(c.offset==bytes.size)
        return out
    }
    private fun readBlock(f:RandomAccessFile,h:Handle):ByteArray {
        require(h.size in 0..blockLimit && h.offset.toLong()+h.size+5<=f.length())
        f.seek(h.offset.toLong())
        val data=ByteArray(h.size)
        f.readFully(data)
        return when(f.readUnsignedByte()){
            0->data
            1->expand(data)
            else->throw IllegalArgumentException("unknown table compression")
        }
    }
    private fun entries(block:ByteArray,visit:(ByteArray, Int, Int)->Unit) {
        val n=block.size
        require(n>=4)
        var restarts=0L
        for(i in 0..3) restarts=restarts or ((block[n-4+i].toLong() and 255) shl (8*i))
        require(restarts <= (n-4)/4)
        val end=n-4-restarts.toInt()*4
        val c=Cursor(block)
        var key=ByteArray(0)
        var previousSize=0
        while(c.offset<end){
            val shared=c.integer();val suffix=c.integer();val valueSize=c.integer()
            require(shared<=previousSize && suffix<=end-c.offset && valueSize<=end-c.offset-suffix)
            require(shared.toLong()+suffix<=blockLimit)
            previousSize=shared+suffix
            val next=key.copyOf(minOf(128,previousSize))
            if(shared<next.size) block.copyInto(next,shared,c.offset,c.offset+next.size-shared)
            key=next
            c.offset+=suffix
            visit(key,c.offset,valueSize)
            c.offset+=valueSize
        }
        require(c.offset==end)
    }
    fun origins(file:File, budget:Long, add:(String)->Unit):Long {
        var cost=0L
        RandomAccessFile(file,"r").use { f->
            require(f.length() in 48..Int.MAX_VALUE.toLong())
            f.seek(f.length()-48)
            val footer=ByteArray(48);f.readFully(footer)
            val magic=byteArrayOf(0x57,0xfb.toByte(),0x80.toByte(),0x8b.toByte(),0x24,0x75,0x47,0xdb.toByte())
            require(footer.copyOfRange(40,48).contentEquals(magic))
            val c=Cursor(footer)
            handle(c) // metaindex
            val index=readBlock(f,handle(c))
            cost+=index.size
            entries(index){_,at,len->
                val entry=Cursor(index,at);val dataHandle=handle(entry)
                require(entry.offset<=at+len && dataHandle.size<=budget-cost)
                val block=readBlock(f,dataHandle)
                cost+=maxOf(block.size,dataHandle.size)
                require(cost<=budget)
                entries(block){key,_,_->
                    // LevelDB internal keys end with the 8-byte sequence / type trailer.
                    val size=key.size-8
                    if(size>0 && (key[0]=='M'.code.toByte()||key[0]=='_'.code.toByte())) {
                        val start=String(key,0,minOf(size,80),Charsets.ISO_8859_1)
                        val raw=when{
                            start.startsWith("META:")->start.removePrefix("META:")
                            start.startsWith("METAACCESS:")->start.removePrefix("METAACCESS:")
                            start.startsWith("_") && start.contains('\u0000')-> start.substring(1,start.indexOf('\u0000'))
                            else->""
                        }
                        LegacyPlaybooks.origin(raw)?.let(add)
                    }
                }
            }
        }
        return cost
    }
}
