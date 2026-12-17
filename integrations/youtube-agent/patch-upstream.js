'use strict';

const fs = require('node:fs');
const path = require('node:path');

const root = '/opt/youtube-agent';

function replaceExactlyOnce(relativePath, before, after) {
  const filePath = path.join(root, relativePath);
  const source = fs.readFileSync(filePath, 'utf8');
  const first = source.indexOf(before);
  if (first < 0 || source.indexOf(before, first + before.length) >= 0) {
    throw new Error(`Expected exactly one patch target in ${relativePath}`);
  }
  fs.writeFileSync(filePath, source.slice(0, first) + after + source.slice(first + before.length));
}

replaceExactlyOnce(
  'index.js',
  "const crypto = require('crypto');",
  "const crypto = require('crypto');\nconst { sanitizeResearchSources, evaluateScriptEvidence } = require('./research-source-validator');"
);

replaceExactlyOnce(
  'index.js',
  "    this.logger.info(`Script generated: ${script.title}`);",
  "    const evidenceAssessment = evaluateScriptEvidence(script, strategy.researchSources || []);\n" +
    "    script.researchEvidence = strategy.researchSources || [];\n" +
    "    script.factCheckRequired = evidenceAssessment.factCheckRequired;\n" +
    "    script.unverifiedClaimCount = evidenceAssessment.unverifiedClaimCount;\n" +
    "    script.metadata = { ...(script.metadata || {}), evidenceAssessment };\n" +
    "    if (script.factCheckRequired) {\n" +
    "      this.logger.warn('Script requires explicit human fact-check before approval: ' + JSON.stringify(evidenceAssessment));\n" +
    "    }\n" +
    "    this.logger.info(`Script generated: ${script.title}`);"
);

replaceExactlyOnce(
  'index.js',
  "const reviewStatus = quality.passed\n        ? (approvalRequired ? 'needs_review' : 'approved')\n        : 'needs_attention';",
  "const reviewStatus = quality.passed\n        ? ((approvalRequired || script.factCheckRequired) ? 'needs_review' : 'approved')\n        : 'needs_attention';"
);

replaceExactlyOnce(
  'utils/ai-video-generator.js',
  'scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2:black',
  'scale=1080:1920:force_original_aspect_ratio=decrease,pad=1080:1920:(ow-iw)/2:(oh-ih)/2:black'
);
replaceExactlyOnce(
  'utils/ai-video-generator.js',
  '      await page.setViewportSize({ width: 1920, height: 1080 });',
  '      await page.setViewportSize({ width: 1080, height: 1920 });'
);
replaceExactlyOnce(
  'utils/ai-video-generator.js',
  '            width: 1920px;\n            height: 1080px;',
  '            width: 1080px;\n            height: 1920px;'
);
replaceExactlyOnce(
  'utils/ai-video-generator.js',
  '    let width = 1920;\n    let height = 1080;',
  '    let width = 1080;\n    let height = 1920;'
);
replaceExactlyOnce(
  'agents/production-management-agent.js',
  "        format: 'mp4',\n        resolution: '1920x1080',\n        fps: 30,",
  "        format: 'mp4',\n        resolution: '1080x1920',\n        fps: 30,"
);
replaceExactlyOnce(
  'agents/production-management-agent.js',
  "        duration: productionData.estimatedDuration,\n        generatedWith: 'AI',\n        resolution: '1920x1080',",
  "        duration: productionData.estimatedDuration,\n        generatedWith: 'AI',\n        resolution: '1080x1920',"
);

replaceExactlyOnce(
  'schedules/daily-automation.js',
  '    this.scheduledTasks = new Map();\n    this.isEnabled = true;',
  '    this.scheduledTasks = new Map();\n    this.isEnabled = false;'
);

replaceExactlyOnce(
  'schedules/daily-automation.js',
  `  async resumeAutomation() {
    this.isEnabled = true;
    this.logger.info('Automation resumed');
  }`,
  `  async resumeAutomation() {
    throw new Error('Internal scheduler resume is disabled; use the platform orchestrator');
  }`
);

replaceExactlyOnce(
  'index.js',
  `    const strategyContext = rawStrategyContext || {};`,
  `    let strategyContext = rawStrategyContext || {};`
);
replaceExactlyOnce(
  'index.js',
  `    const profile = await this.db.getChannelProfile() || {};
    const lengthLabels = { short: '2-4 minutes', medium: '8-12 minutes', long: '15-20 minutes' };`,
  `    const profile = await this.db.getChannelProfile() || {};
    const channelStrategy = await this.db.getChannelStrategy() || {};
    if (typeof this.agents.strategy?.researchAndPlanChannel === 'function') {
      try {
        const researchResult = await this.runGenerationStage(jobId, 'research', 5, () =>
          this.agents.strategy.researchAndPlanChannel({ ...channelStrategy, videos_per_run: 1 })
        );
        const rawSourceCatalog = researchResult?.research?.sourceCatalog || [];
        const validatedSourceCatalog = sanitizeResearchSources(rawSourceCatalog);
        const rejectedSourceCount = rawSourceCatalog.length - validatedSourceCatalog.length;
        if (rejectedSourceCount > 0) {
          this.logger.warn('Research source validation rejected ' + rejectedSourceCount + ' unsafe, malformed, duplicate, or incomplete source entries');
        }
        const plan = Array.isArray(researchResult?.plan) ? researchResult.plan : [];
        const planned = plan.find(item => item.topic === topic) || plan[0] || {};
        strategyContext = {
          ...strategyContext,
          objective: strategyContext.objective || channelStrategy.objective,
          audience: strategyContext.audience || channelStrategy.audience,
          valueProposition: strategyContext.valueProposition || channelStrategy.value_proposition,
          constraints: strategyContext.constraints || channelStrategy.constraints,
          pillar: strategyContext.pillar || planned.pillar || channelStrategy.contentPillars?.[0] || null,
          angle: planned.angle || strategyContext.angle,
          rationale: planned.rationale || strategyContext.rationale,
          researchSources: validatedSourceCatalog
        };
      } catch (error) {
        this.logger.warn('Live research stage unavailable; continuing with saved channel strategy: ' + error.message);
      }
    }
    const lengthLabels = { short: '1-3 minutes', medium: '8-12 minutes', long: '15-20 minutes' };`
);

replaceExactlyOnce(
  'index.js',
  `      const job = await this.startGenerationJob({ topic: idea.topic, style: idea.style, length: req.body?.length || 'medium', source: 'idea' });`,
  `      const channelStrategy = await this.db.getChannelStrategy() || {};
      const job = await this.startGenerationJob({
        topic: idea.topic,
        style: idea.style || channelStrategy.default_format,
        length: req.body?.length || channelStrategy.default_length || 'medium',
        source: 'idea',
        strategyContext: {
          objective: channelStrategy.objective,
          audience: channelStrategy.audience,
          valueProposition: channelStrategy.value_proposition,
          constraints: channelStrategy.constraints,
          pillar: channelStrategy.contentPillars?.[0] || null
        }
      });`
);

replaceExactlyOnce(
  'index.js',
  `    this.app.post('/api/automation/:action', protect, async (req, res) => {
      if (!this.scheduler) return res.status(409).json({ error: 'Finish setup before controlling automation' });
      const { action } = req.params;
      if (action === 'pause') {
        await this.scheduler.pauseAutomation();
        await this.db.setSetting('automation_paused', 'true');
      } else if (action === 'resume') {
        await this.scheduler.resumeAutomation();
        await this.db.setSetting('automation_paused', 'false');
      } else {
        return res.status(400).json({ error: 'Action must be pause or resume' });
      }
      return res.json({ success: true, paused: !this.scheduler.isEnabled });
    });`,
  `    this.app.post('/api/automation/:action', protect, async (_req, res) => {
      return res.status(403).json({
        error: 'Internal scheduler is disabled; use the platform Master Orchestrator'
      });
    });`
);

replaceExactlyOnce(
  'routes/workspaces-routes.js',
  `  router.post('/:workspaceId/automation/:action', protect, async (req, res) => {
    try {
      if (agent.demoMode) {
        return res.status(403).json({ success: false, error: 'Automation controls are disabled in interactive demo mode' });
      }
      if (!agent.workspaces) {
        return res.status(503).json({ success: false, error: 'Multi-channel workspace manager is not initialized' });
      }
      const result = await agent.workspaces.setChannelAutomation(req.params.workspaceId, req.params.action);
      agent.sse?.broadcast('portfolio_updated', { action: 'workspace_automation_changed', workspaceId: result.id });
      return res.json({ success: true, result });
    } catch (error) {
      return res.status(error.status || 400).json({ success: false, error: error.message, code: error.code });
    }
  });`,
  `  router.post('/:workspaceId/automation/:action', protect, async (_req, res) => {
    return res.status(403).json({
      success: false,
      error: 'Internal scheduler is disabled; use the platform Master Orchestrator'
    });
  });`
);

replaceExactlyOnce(
  'routes/workspaces-routes.js',
  `  router.post('/:workspaceId/automation/:action', protect, async (_req, res) => {
    return res.status(403).json({
      success: false,
      error: 'Internal scheduler is disabled; use the platform Master Orchestrator'
    });
  });`,
  `  router.put('/:workspaceId/tokens', protect, async (req, res) => {
    try {
      if (agent.demoMode) {
        return res.status(403).json({ success: false, error: 'Credential updates are disabled in demo mode' });
      }
      if (!agent.workspaces) {
        return res.status(503).json({ success: false, error: 'Multi-channel workspace manager is not initialized' });
      }
      const workspaceId = req.params.workspaceId;
      const ctx = agent.workspaces.requireContext(workspaceId);
      const incoming = req.body?.youtube;
      if (!incoming || typeof incoming !== 'object' || !incoming.access_token || !incoming.refresh_token) {
        return res.status(400).json({ success: false, error: 'A YouTube access token and refresh token are required' });
      }
      const allowed = ['access_token', 'refresh_token', 'scope', 'token_type', 'expiry_date', 'id_token'];
      const youtube = Object.fromEntries(allowed.filter(key => incoming[key] !== undefined).map(key => [key, incoming[key]]));
      ctx.credentials.tokens = { ...(ctx.credentials.tokens || {}), youtube };
      await ctx.credentials.saveTokens();
      await agent.workspaces.reloadWorkspaceRuntime(workspaceId);
      const refreshed = agent.workspaces.requireContext(workspaceId);
      return res.json({ success: true, result: { youtubeAuthenticated: Boolean(refreshed.credentials?.tokens?.youtube?.refresh_token) } });
    } catch (error) {
      return res.status(error.status || 400).json({ success: false, error: error.message, code: error.code });
    }
  });
  router.post('/:workspaceId/automation/:action', protect, async (_req, res) => {
    return res.status(403).json({
      success: false,
      error: 'Internal scheduler is disabled; use the platform Master Orchestrator'
    });
  });`
);

replaceExactlyOnce(
  'routes/workspaces-routes.js',
  `  router.put('/:workspaceId/tokens', protect, async (req, res) => {`,
  `  router.put('/:workspaceId/automation-policy', protect, async (req, res) => {
    try {
      if (!agent.workspaces) {
        return res.status(503).json({ success: false, error: 'Multi-channel workspace manager is not initialized' });
      }
      const ctx = agent.workspaces.requireContext(req.params.workspaceId);
      const approvalRequired = req.body?.approvalRequired !== false;
      const privacyStatus = ['private', 'unlisted', 'public'].includes(req.body?.privacyStatus)
        ? req.body.privacyStatus
        : 'private';
      await ctx.db.setSetting('approval_required', String(approvalRequired));
      await ctx.db.setSetting('default_privacy_status', privacyStatus);
      return res.json({ success: true, result: { workspaceId: req.params.workspaceId, approvalRequired, privacyStatus } });
    } catch (error) {
      return res.status(error.status || 400).json({ success: false, error: error.message, code: error.code });
    }
  });

  router.put('/:workspaceId/tokens', protect, async (req, res) => {`
);

replaceExactlyOnce(
  'agents/publishing-scheduling-agent.js',
  `          privacyStatus: productionData.privacyStatus || process.env.DEFAULT_PRIVACY_STATUS || 'private',`,
  `          privacyStatus: productionData.privacyStatus || await this.db.getSetting('default_privacy_status') || process.env.DEFAULT_PRIVACY_STATUS || 'private',`
);

replaceExactlyOnce(
  'agents/publishing-scheduling-agent.js',
  `      if (!scheduleEntry) {
        throw new Error(\`Content not found in queue: \${contentId}\`);
      }
      if (scheduleEntry.status === 'published') return scheduleEntry;`,
  `      if (!scheduleEntry) {
        throw new Error(\`Content not found in queue: \${contentId}\`);
      }
      if (scheduleEntry.status === 'published') return scheduleEntry;
      if (['private', 'unlisted', 'public'].includes(options.privacyStatus)) {
        scheduleEntry.metadata = { ...scheduleEntry.metadata, privacyStatus: options.privacyStatus };
        await this.db.updateScheduleEntry(scheduleEntry);
      }`
);

replaceExactlyOnce(
  'index.js',
  `        const result = await this.agents.publishing.publishContent(contentId);
        res.json({ success: true, result });`,
  `        const result = await this.agents.publishing.publishContent(contentId, {
          privacyStatus: req.body?.privacyStatus
        });
        res.json({ success: true, result });`
);

replaceExactlyOnce(
  'index.js',
  `      estimatedDuration: bundle.estimated_duration,
      privacyStatus: editorData.privacyStatus || process.env.DEFAULT_PRIVACY_STATUS || 'private',`,
  `      estimatedDuration: bundle.estimated_duration,
      privacyStatus: editorData.privacyStatus || await this.db.getSetting('default_privacy_status') || process.env.DEFAULT_PRIVACY_STATUS || 'private',`
);

replaceExactlyOnce(
  'index.js',
  `        captions: productionData.assets.captions,
        privacyStatus: editorData.privacyStatus || process.env.DEFAULT_PRIVACY_STATUS || 'private',`,
  `        captions: productionData.assets.captions,
        privacyStatus: editorData.privacyStatus || await this.db.getSetting('default_privacy_status') || process.env.DEFAULT_PRIVACY_STATUS || 'private',`
);

replaceExactlyOnce(
  'utils/channel-workspace-manager.js',
  `    if (action === 'resume' && (ctx.setupRequired || !ctx.scheduler)) {`,
  `    if (action === 'resume') {
      const error = new Error('Internal scheduler resume is disabled; use the platform Master Orchestrator');
      error.status = 403;
      throw error;
    }
    if (action === 'resume' && (ctx.setupRequired || !ctx.scheduler)) {`
);


replaceExactlyOnce(
  'routes/workspaces-routes.js',
  `      const privacyStatus = ['private', 'unlisted', 'public'].includes(req.body?.privacyStatus)
        ? req.body.privacyStatus
        : 'private';
      await ctx.db.setSetting('approval_required', String(approvalRequired));
      await ctx.db.setSetting('default_privacy_status', privacyStatus);
      return res.json({ success: true, result: { workspaceId: req.params.workspaceId, approvalRequired, privacyStatus } });`,
  `      const privacyStatus = ['private', 'unlisted', 'public'].includes(req.body?.privacyStatus)
        ? req.body.privacyStatus
        : 'private';
      const allowAIGeneratedMedia = req.body?.allowAIGeneratedMedia === true;
      const allowAutonomousLearning = req.body?.allowAutonomousLearning === true;
      await ctx.db.setSetting('approval_required', String(approvalRequired));
      await ctx.db.setSetting('default_privacy_status', privacyStatus);
      await ctx.db.setSetting('allow_ai_generated_media', String(allowAIGeneratedMedia));
      await ctx.db.setSetting('allow_autonomous_learning', String(allowAutonomousLearning));
      return res.json({ success: true, result: { workspaceId: req.params.workspaceId, approvalRequired, privacyStatus, allowAIGeneratedMedia, allowAutonomousLearning } });`
);

replaceExactlyOnce(
  'utils/ai-video-generator.js',
  '    this.lastStockAssets = [];',
  '    this.lastStockAssets = [];\n    this.lastGeneratedAssets = [];\n    this.lastImageProvider = null;'
);

replaceExactlyOnce(
  'utils/ai-video-generator.js',
  `        await this.generateImage(enhancedPrompt, imagePath);
        localPaths.push(imagePath);`,
  `        await this.generateImage(enhancedPrompt, imagePath);
        this.lastGeneratedAssets.push({
          origin: 'ai_generated',
          provider: this.lastImageProvider?.name || 'unknown',
          model: this.lastImageProvider?.model || '',
          localPath: imagePath
        });
        localPaths.push(imagePath);`
);

replaceExactlyOnce(
  'utils/ai-video-generator.js',
  `      try {
        return await provider.run();
      } catch (error) {`,
  `      try {
        const generatedPath = await provider.run();
        this.lastImageProvider = { name: provider.name, model: provider.model };
        return generatedPath;
      } catch (error) {`
);

replaceExactlyOnce(
  'utils/ai-video-generator.js',
  `    return paths;
  }

  async simulateVideoGeneration`,
  `    this.lastGeneratedAssets.push(...paths.map(localPath => ({ origin: 'simulated', localPath })));
    return paths;
  }

  async simulateVideoGeneration`
);

replaceExactlyOnce(
  'agents/production-management-agent.js',
  `      this.logger.info('Processing content for production...');`,
  `      this.logger.info('Processing content for production...');
      this.aiVideoGenerator.lastStockAssets = [];
      this.aiVideoGenerator.lastGeneratedAssets = [];
      this.aiVideoGenerator.lastImageProvider = null;`
);

replaceExactlyOnce(
  'agents/production-management-agent.js',
  `      await this.sceneRepair.initializeProduction(productionData, this.aiVideoGenerator.lastVideoResult || {});

      // Mark as ready — or simulated, when no real video could be produced`,
  `      await this.sceneRepair.initializeProduction(productionData, this.aiVideoGenerator.lastVideoResult || {});
      const stockImages = (this.aiVideoGenerator.lastStockAssets || []).map(asset => ({
        origin: 'stock', mediaType: 'image', provider: asset.provider,
        externalId: asset.externalId, sourceUrl: asset.sourceUrl,
        creator: asset.creator, license: asset.license
      }));
      const generatedImages = (this.aiVideoGenerator.lastGeneratedAssets || []).map(asset => ({
        origin: asset.origin, mediaType: 'image', provider: asset.provider || '',
        model: asset.model || ''
      }));
      const stockVideos = (this.aiVideoGenerator.lastVideoResult?.stockAssets || []).map(asset => ({
        origin: 'stock', mediaType: 'video', provider: asset.provider,
        externalId: asset.externalId, sourceUrl: asset.sourceUrl,
        creator: asset.creator, license: asset.license
      }));
      const videoResult = this.aiVideoGenerator.lastVideoResult || {};
      const generatedVideo = videoResult.mode && !['slideshow', 'stock_broll'].includes(videoResult.mode) && videoResult.actualProvider
        ? [{ origin: 'ai_generated', mediaType: 'video', provider: videoResult.actualProvider, model: videoResult.model || '' }]
        : [];
      productionData.mediaProvenance = {
        version: 1,
        assets: [...stockImages, ...generatedImages, ...stockVideos, ...generatedVideo],
        visualAssetCount: Array.isArray(productionData.assets.video?.visualAssets) ? productionData.assets.video.visualAssets.length : 0,
        capturedAt: new Date().toISOString()
      };

      // Mark as ready — or simulated, when no real video could be produced`
);


replaceExactlyOnce(
  'utils/channel-learning-engine.js',
  `primaryKpi: goal.id, autoApply: false`,
  `primaryKpi: goal.id, autoApply: dimension === 'pillar' && best.count >= 4 && weakest.count >= 4`
);

replaceExactlyOnce(
  'agents/content-strategy-agent.js',
  `    const approvedLearnings = this.db.listLearningRecommendations
      ? await this.db.listLearningRecommendations({ status: 'approved', limit: 10 })
      : [];`,
  `    const autonomousLearningEnabled = this.db.getSetting
      ? (await this.db.getSetting('allow_autonomous_learning')) === 'true'
      : false;
    if (autonomousLearningEnabled && this.db.listLearningRecommendations && this.db.reviewLearningRecommendation) {
      const pendingLearnings = await this.db.listLearningRecommendations({ status: 'pending', limit: 50 });
      for (const item of pendingLearnings) {
        const evidence = item.evidence || {};
        const proposed = item.proposedChange || {};
        const dimension = evidence.dimension || proposed.dimension;
        const allowedDimension = ['format', 'length', 'hookLength', 'titleLength'].includes(item.category) ||
          (item.category === 'outcome_alignment' && dimension === 'pillar' && Boolean(proposed.primaryKpi) && proposed.autoApply === true);
        const bestCount = Number(evidence.best?.count || 0);
        const weakestCount = Number(evidence.weakest?.count || 0);
        if (item.confidence === 'high' && allowedDimension && proposed.target === 'future_plans' &&
            bestCount >= 4 && weakestCount >= 4) {
          await this.db.reviewLearningRecommendation(item.id, 'approved');
        }
      }
    }
    const approvedLearnings = this.db.listLearningRecommendations
      ? await this.db.listLearningRecommendations({ status: 'approved', limit: 10 })
      : [];`
);

replaceExactlyOnce(
  'agents/content-strategy-agent.js',
  `...(approvedLearnings.length ? ['Operator-approved channel performance learnings'] : [])`,
  `...(approvedLearnings.length ? ['Approved channel performance learnings'] : [])`
);

replaceExactlyOnce(
  'agents/content-strategy-agent.js',
  `Operator-approved performance learnings to apply: \${JSON.stringify(research.approvedLearnings)}`,
  `Approved performance learnings to apply: \${JSON.stringify(research.approvedLearnings)}`
);


replaceExactlyOnce(
  'index.js',
  `        return res.json({
          success: true,
          result: report.retentionSnapshot || null,
          retention: report.retention
        });`,
  `        return res.json({
          success: true,
          result: report.retentionSnapshot || null,
          retention: report.retention,
          learning: report.learningSnapshot || null,
          analytics: { simulated: report.analytics?.simulated === true }
        });`
);


replaceExactlyOnce(
  'agents/analytics-optimization-agent.js',
  `    this.performanceData = new Map();
    this.learning = new ChannelLearningEngine(db);`,
  `    this.performanceData = new Map();
    this.lastDiscoveryAt = 0;
    this.lastDiscoveryVideoIds = [];
    this.learning = new ChannelLearningEngine(db);`
);

replaceExactlyOnce(
  'agents/analytics-optimization-agent.js',
  `  async getRecentAnalytics(days = 7) {
    const recentReports = Array.from(this.performanceData.values())`,
  `  async discoverAndAnalyzeRecentVideos(limit = 5) {
    if (!this.youtube || !this.youtube.channels?.list || !this.youtube.playlistItems?.list) return [];
    const now = Date.now();
    if (now - this.lastDiscoveryAt < 6 * 60 * 60 * 1000) return this.lastDiscoveryVideoIds;
    this.lastDiscoveryAt = now;
    try {
      const channelResponse = await this.youtube.channels.list({ part: 'contentDetails', mine: true });
      const uploadsPlaylistId = channelResponse.data.items?.[0]?.contentDetails?.relatedPlaylists?.uploads;
      if (!uploadsPlaylistId) return [];
      const playlistResponse = await this.youtube.playlistItems.list({
        part: 'snippet,contentDetails',
        playlistId: uploadsPlaylistId,
        maxResults: Math.max(1, Math.min(10, Number(limit) || 5))
      });
      const videoIds = [...new Set((playlistResponse.data.items || [])
        .map(item => item.contentDetails?.videoId || item.snippet?.resourceId?.videoId)
        .filter(Boolean))].slice(0, Math.max(1, Math.min(10, Number(limit) || 5)));
      this.lastDiscoveryVideoIds = videoIds;
      for (const videoId of videoIds) {
        const existing = this.performanceData.get(videoId);
        const analyzedAt = existing?.analyzedAt ? new Date(existing.analyzedAt).getTime() : 0;
        if (analyzedAt && now - analyzedAt < 24 * 60 * 60 * 1000) continue;
        try {
          await this.analyzeVideoPerformance(videoId, { measurementWindow: '7d' });
        } catch (error) {
          this.logger.warn('Automatic analytics analysis failed for ' + videoId + ': ' + error.message);
        }
      }
      return videoIds;
    } catch (error) {
      this.logger.warn('Automatic recent-video discovery unavailable: ' + error.message);
      return [];
    }
  }

  async getRecentAnalytics(days = 7) {
    const autonomousLearningEnabled = this.db.getSetting
      ? (await this.db.getSetting('allow_autonomous_learning')) === 'true'
      : false;
    if (autonomousLearningEnabled) await this.discoverAndAnalyzeRecentVideos(5);
    const recentReports = Array.from(this.performanceData.values())`
);

const upstreamIndex = fs.readFileSync(path.join(root, 'index.js'), 'utf8');
const scheduler = fs.readFileSync(path.join(root, 'schedules/daily-automation.js'), 'utf8');
const workspaceRoutes = fs.readFileSync(path.join(root, 'routes/workspaces-routes.js'), 'utf8');
const workspaceManager = fs.readFileSync(path.join(root, 'utils/channel-workspace-manager.js'), 'utf8');
const publishingScheduling = fs.readFileSync(path.join(root, 'agents/publishing-scheduling-agent.js'), 'utf8');
const videoGenerator = fs.readFileSync(path.join(root, 'utils/ai-video-generator.js'), 'utf8');
const productionManager = fs.readFileSync(path.join(root, 'agents/production-management-agent.js'), 'utf8');
const contentStrategy = fs.readFileSync(path.join(root, 'agents/content-strategy-agent.js'), 'utf8');
const channelLearning = fs.readFileSync(path.join(root, 'utils/channel-learning-engine.js'), 'utf8');
const analyticsAgent = fs.readFileSync(path.join(root, 'agents/analytics-optimization-agent.js'), 'utf8');
if (!videoGenerator.includes('scale=1080:1920') || !videoGenerator.includes('width: 1080, height: 1920') || !productionManager.includes("resolution: '1080x1920'") || !upstreamIndex.includes('sanitizeResearchSources') || !upstreamIndex.includes('evaluateScriptEvidence') || !upstreamIndex.includes('factCheckRequired') || !upstreamIndex.includes('validatedSourceCatalog') || !upstreamIndex.includes('researchAndPlanChannel') || !upstreamIndex.includes("'research', 5") || !upstreamIndex.includes('strategyContext: {') || !upstreamIndex.includes('channelStrategy.contentPillars?.[0]') || !upstreamIndex.includes('channelStrategy.default_format') || !upstreamIndex.includes("short: '1-3 minutes'") ||
    !scheduler.includes('this.isEnabled = false;') ||
    !scheduler.includes('Internal scheduler resume is disabled') ||
    !workspaceRoutes.includes('Internal scheduler is disabled; use the platform Master Orchestrator') ||
    !workspaceRoutes.includes('router.put(\'/:workspaceId/tokens\'') ||
    !workspaceRoutes.includes('youtubeAuthenticated') ||
    !workspaceRoutes.includes('router.put(\'/:workspaceId/automation-policy\'') ||
    !workspaceRoutes.includes('default_privacy_status') ||
    !workspaceRoutes.includes('allow_ai_generated_media') ||
    !workspaceRoutes.includes('allow_autonomous_learning') ||
    !contentStrategy.includes('allow_autonomous_learning') ||
    !contentStrategy.includes('reviewLearningRecommendation') ||
    !contentStrategy.includes("dimension === 'pillar'") ||
    !channelLearning.includes("autoApply: dimension === 'pillar' && best.count >= 4 && weakest.count >= 4") ||
    !contentStrategy.includes('bestCount >= 4 && weakestCount >= 4') ||
    !analyticsAgent.includes('discoverAndAnalyzeRecentVideos') ||
    !upstreamIndex.includes('learning: report.learningSnapshot || null') ||
    !productionManager.includes('productionData.mediaProvenance') ||
    !videoGenerator.includes('lastGeneratedAssets.push') ||
    !publishingScheduling.includes("getSetting('default_privacy_status')") ||
    !workspaceManager.includes('Internal scheduler resume is disabled')) {
  throw new Error('Scheduler safety verification failed');
}
console.log('Applied and verified platform-only scheduler controls, validated research sources, evidence-aware script review, vertical 9:16 Shorts rendering, and channel strategy context for idea generation, evidence-gated autonomous learning (including sample-gated KPI-aligned pillar allocation), per-channel YouTube privacy settings, and media provenance capture.');
