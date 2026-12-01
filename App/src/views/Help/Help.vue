<template>
    <div class="help-wiki-layout">
        <aside class="wiki-sidebar" aria-label="Help Wiki Navigation">
            <div class="wiki-sidebar-header">
                <h1 class="wiki-brand-title">Help &amp; Wiki</h1>
                <p class="wiki-brand-subtitle">Guides and references for Floowsynk</p>
            </div>

            <div class="wiki-search-box">
                <i class="pi pi-search wiki-search-icon" aria-hidden="true"></i>
                <input
                    v-model="searchQuery"
                    type="search"
                    class="wiki-search-input"
                    placeholder="Search articles..."
                    aria-label="Search help articles"
                />
            </div>

            <nav v-if="groupedArticles.length > 0" class="wiki-nav-groups">
                <div
                    v-for="group in groupedArticles"
                    :key="group.category"
                    class="wiki-nav-group"
                >
                    <div class="wiki-nav-category">{{ group.category }}</div>
                    <ul class="wiki-nav-list">
                        <li v-for="article in group.articles" :key="article.id">
                            <button
                                type="button"
                                class="wiki-nav-item"
                                :class="{ active: activeArticle?.id === article.id }"
                                @click="selectArticle(article.id)"
                            >
                                {{ article.title }}
                            </button>
                        </li>
                    </ul>
                </div>
            </nav>

            <div v-else class="wiki-empty-search">
                <p>No articles match "{{ searchQuery }}".</p>
                <button type="button" class="wiki-clear-btn" @click="searchQuery = ''">
                    Clear search
                </button>
            </div>
        </aside>

        <main class="wiki-content">
            <article v-if="activeArticle" class="wiki-article">
                <header class="wiki-article-header">
                    <div class="wiki-article-meta">
                        <span class="wiki-category-badge">{{ activeArticle.category }}</span>
                        <span class="wiki-read-time">{{ activeArticle.readTime }}</span>
                    </div>
                    <h2 class="wiki-article-title">{{ activeArticle.title }}</h2>
                    <p class="wiki-article-summary">{{ activeArticle.summary }}</p>
                    <div v-if="activeArticle.tags.length" class="wiki-tags">
                        <span v-for="tag in activeArticle.tags" :key="tag" class="wiki-tag">
                            #{{ tag }}
                        </span>
                    </div>
                </header>

                <div class="wiki-article-body">
                    <section
                        v-for="(section, idx) in activeArticle.sections"
                        :key="idx"
                        class="wiki-section"
                    >
                        <h3 class="wiki-section-heading">{{ section.heading }}</h3>
                        <p
                            v-for="(paragraph, pIdx) in section.paragraphs"
                            :key="pIdx"
                            class="wiki-paragraph"
                        >
                            {{ paragraph }}
                        </p>

                        <ul v-if="section.bullets?.length" class="wiki-bullets">
                            <li v-for="(bullet, bIdx) in section.bullets" :key="bIdx">
                                {{ bullet }}
                            </li>
                        </ul>

                        <pre v-if="section.code" class="wiki-code-block"><code>{{ section.code.snippet }}</code></pre>

                        <div v-if="section.tip" class="wiki-callout">
                            <strong>Tip:</strong> {{ section.tip }}
                        </div>
                    </section>
                </div>

                <footer class="wiki-article-footer">
                    <button
                        v-if="previousArticle"
                        type="button"
                        class="wiki-pager-btn prev"
                        @click="selectArticle(previousArticle.id)"
                    >
                        <span class="pager-label">&larr; Previous</span>
                        <span class="pager-title">{{ previousArticle.title }}</span>
                    </button>
                    <span v-else></span>

                    <button
                        v-if="nextArticle"
                        type="button"
                        class="wiki-pager-btn next"
                        @click="selectArticle(nextArticle.id)"
                    >
                        <span class="pager-label">Next &rarr;</span>
                        <span class="pager-title">{{ nextArticle.title }}</span>
                    </button>
                </footer>
            </article>
        </main>
    </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { WIKI_ARTICLES, WIKI_CATEGORIES } from './Help.constants';
import type { WikiArticle, WikiCategory } from './Help.types';

const searchQuery = ref('');
const selectedArticleId = ref<string>(WIKI_ARTICLES[0].id);

const filteredArticles = computed<WikiArticle[]>(() => {
    const q = searchQuery.value.trim().toLowerCase();
    if (!q) {
        return WIKI_ARTICLES;
    }
    return WIKI_ARTICLES.filter((article) => {
        const haystack = [
            article.title,
            article.summary,
            article.category,
            ...article.tags,
            ...article.sections.flatMap((s) => [s.heading, ...s.paragraphs])
        ]
            .join(' ')
            .toLowerCase();
        return haystack.includes(q);
    });
});

const groupedArticles = computed<{ category: WikiCategory; articles: WikiArticle[] }[]>(() => {
    return WIKI_CATEGORIES.map((category) => ({
        category,
        articles: filteredArticles.value.filter((a) => a.category === category)
    })).filter((group) => group.articles.length > 0);
});

const activeArticle = computed<WikiArticle | undefined>(() => {
    return (
        WIKI_ARTICLES.find((a) => a.id === selectedArticleId.value) ??
        filteredArticles.value[0] ??
        WIKI_ARTICLES[0]
    );
});

const activeIndex = computed(() =>
    WIKI_ARTICLES.findIndex((a) => a.id === activeArticle.value?.id)
);

const previousArticle = computed<WikiArticle | null>(() =>
    activeIndex.value > 0 ? WIKI_ARTICLES[activeIndex.value - 1] : null
);

const nextArticle = computed<WikiArticle | null>(() =>
    activeIndex.value >= 0 && activeIndex.value < WIKI_ARTICLES.length - 1
        ? WIKI_ARTICLES[activeIndex.value + 1]
        : null
);

function selectArticle(id: string) {
    selectedArticleId.value = id;
    if (typeof window !== 'undefined') {
        window.history.replaceState(null, '', `#${id}`);
        window.scrollTo({ top: 0, behavior: 'smooth' });
    }
}

onMounted(() => {
    const hashId = window.location.hash.replace(/^#/, '');
    if (hashId && WIKI_ARTICLES.some((a) => a.id === hashId)) {
        selectedArticleId.value = hashId;
    }
});
</script>

<style scoped src="./Help.styles.css"></style>
