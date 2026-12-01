import { describe, it, expect, beforeEach } from 'vitest';
import { nextTick } from 'vue';
import { mount } from '@vue/test-utils';
import Help from '../Help.vue';
import { WIKI_ARTICLES } from '../Help.constants';

describe('Help Wiki Page', () => {
    beforeEach(() => {
        window.history.replaceState(null, '', '#');
        window.scrollTo = () => {};
    });

    it('renders the wiki sidebar, article list, and default first article', () => {
        const wrapper = mount(Help);

        expect(wrapper.find('.wiki-brand-title').text()).toBe('Help & Wiki');
        expect(wrapper.findAll('.wiki-nav-item').length).toBe(WIKI_ARTICLES.length);
        expect(wrapper.find('.wiki-article-title').text()).toBe(WIKI_ARTICLES[0].title);
        expect(wrapper.find('.wiki-article-summary').text()).toBe(WIKI_ARTICLES[0].summary);
    });

    it('switches articles when clicking sidebar items and pager buttons', async () => {
        const wrapper = mount(Help);

        const navItems = wrapper.findAll('.wiki-nav-item');
        await navItems[2].trigger('click');

        expect(wrapper.find('.wiki-article-title').text()).toBe(WIKI_ARTICLES[2].title);
        expect(navItems[2].classes()).toContain('active');

        const prevBtn = wrapper.find('.wiki-pager-btn.prev');
        expect(prevBtn.exists()).toBe(true);
        await prevBtn.trigger('click');
        expect(wrapper.find('.wiki-article-title').text()).toBe(WIKI_ARTICLES[1].title);

        const nextBtn = wrapper.find('.wiki-pager-btn.next');
        expect(nextBtn.exists()).toBe(true);
        await nextBtn.trigger('click');
        expect(wrapper.find('.wiki-article-title').text()).toBe(WIKI_ARTICLES[2].title);
    });

    it('filters articles by search query and supports clearing empty results', async () => {
        const wrapper = mount(Help);
        const searchInput = wrapper.find('.wiki-search-input');

        await searchInput.setValue('Goja');
        const filteredItems = wrapper.findAll('.wiki-nav-item');
        expect(filteredItems.length).toBeGreaterThan(0);
        expect(filteredItems.some((item) => item.text().includes('Goja'))).toBe(true);

        await searchInput.setValue('nonexistent-xyz-query');
        expect(wrapper.findAll('.wiki-nav-item').length).toBe(0);
        expect(wrapper.find('.wiki-empty-search').exists()).toBe(true);

        await wrapper.find('.wiki-clear-btn').trigger('click');
        expect(wrapper.findAll('.wiki-nav-item').length).toBe(WIKI_ARTICLES.length);
    });

    it('loads an article matching the URL hash on mount', async () => {
        const target = WIKI_ARTICLES[3];
        window.history.replaceState(null, '', `#${target.id}`);

        const wrapper = mount(Help);
        await nextTick();
        expect(wrapper.find('.wiki-article-title').text()).toBe(target.title);
    });
});
