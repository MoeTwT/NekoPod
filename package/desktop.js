Ext.ns('MoeTwT.NekoPod');
Ext.define('MoeTwT.NekoPod.Window', {
  extend: 'SYNO.SDS.AppWindow',
  constructor: function (options) {
    var frame={tag:'iframe',title:'NekoPod',src:'/webman/3rdparty/NekoPod/index.html?v=@BUILD@',style:'border:0;width:100%;height:100%;display:block'};
    this.callParent([Ext.apply({title:'NekoPod',width:1080,height:690,minWidth:480,minHeight:385,resizable:true,minimizable:true,maximizable:true,layout:'fit',items:[{xtype:'box',autoEl:frame}]},options)]);
    var notify=visible=>this.getEl()?.dom?.querySelector('iframe')?.contentWindow?.postMessage({type:'nekopod-visible',visible},location.origin);
    this.on('hide',()=>notify(false));this.on('minimize',()=>notify(false));
    this.on('show',()=>notify(true));this.on('restore',()=>notify(true));
  }
});
Ext.define('MoeTwT.NekoPod.Application',{extend:'SYNO.SDS.AppInstance',appWindowName:'MoeTwT.NekoPod.Window'});
